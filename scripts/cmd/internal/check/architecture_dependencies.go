// architecture_dependencies.go 校验 platform.architecture.dependencies：
// 源文件分层覆盖、Go/Web 内部依赖方向与每层允许导入的库（含禁止导入与文件级例外）。
package check

import (
	"bufio"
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

type archLayer struct {
	Name     string
	Language string
	In       string
	Exclude  []string
	MayUse   []string
	Packages []string
}

type archForbiddenImport struct {
	From   string
	Import string
	Except []string
	Reason string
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

func (c *Checker) archIgnorePatterns() []string {
	if doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/architecture/layout.yaml")); err == nil {
		if ignores := archStringList(doc["ignore"]); len(ignores) > 0 {
			return ignores
		}
	}
	return []string{
		"**/node_modules/**", "**/.git/**", "**/dist/**", "**/.cache/**", "**/build/**",
		"**/coverage/**", "**/test-results/**", "**/playwright-report/**", "**/.vite/**",
		"**/.DS_Store", "**/.gitkeep", "**/*.tsbuildinfo", "**/coverage.out",
	}
}

func (c *Checker) loadArchDependencies() (string, []archLayer, []archForbiddenImport, map[string]archLayer) {
	depsPath := filepath.Join(c.root, "contracts/platform/architecture/dependencies.yaml")
	doc, err := loadYAML(depsPath)
	if err != nil {
		return "", nil, nil, nil
	}
	rel := relPath(c.root, depsPath)
	layers := make([]archLayer, 0)
	byName := map[string]archLayer{}
	for _, raw := range asList(doc["layers"]) {
		item, _ := asMap(raw)
		layer := archLayer{
			Name:     stringValue(item["name"]),
			Language: stringValue(item["language"]),
			In:       stringValue(item["in"]),
			Exclude:  archStringList(item["exclude"]),
			MayUse:   archStringList(item["may_use"]),
			Packages: archStringList(item["packages"]),
		}
		if layer.Name == "" {
			continue
		}
		if _, dup := byName[layer.Name]; dup {
			c.rulef("dependencies-layer", "%s: duplicate layer name %q", rel, layer.Name)
			continue
		}
		if layer.Language != "go" && layer.Language != "web" {
			c.rulef("dependencies-layer", "%s: layer %s language %q must be go or web", rel, layer.Name, layer.Language)
		}
		if !validRepoGlob(layer.In) {
			c.rulef("dependencies-layer", "%s: layer %s in %q must be a repo-relative glob", rel, layer.Name, layer.In)
		}
		for _, pattern := range layer.Exclude {
			if !validRepoGlob(pattern) {
				c.rulef("dependencies-layer", "%s: layer %s exclude %q must be a repo-relative glob", rel, layer.Name, pattern)
			}
		}
		byName[layer.Name] = layer
		layers = append(layers, layer)
	}
	for _, layer := range layers {
		for _, dep := range layer.MayUse {
			if _, ok := byName[dep]; !ok {
				c.rulef("dependencies-layer", "%s: layer %s may_use references unknown layer %s", rel, layer.Name, dep)
			}
		}
	}
	forbiddens := make([]archForbiddenImport, 0)
	for i, raw := range asList(doc["forbidden_imports"]) {
		item, _ := asMap(raw)
		f := archForbiddenImport{
			From:   stringValue(item["from"]),
			Import: stringValue(item["import"]),
			Except: archStringList(item["except"]),
			Reason: stringValue(item["reason"]),
		}
		if f.From == "" || f.Import == "" {
			c.rulef("dependencies-layer", "%s: forbidden_imports[%d] requires non-empty from and import", rel, i)
			continue
		}
		if !validRepoGlob(f.From) {
			c.rulef("dependencies-layer", "%s: forbidden_imports[%d].from %q must be a repo-relative glob", rel, i, f.From)
		}
		if !validRepoGlob(f.Import) {
			c.rulef("dependencies-layer", "%s: forbidden_imports[%d].import %q must be a valid import pattern", rel, i, f.Import)
		}
		for _, e := range f.Except {
			if !validRepoGlob(e) {
				c.rulef("dependencies-layer", "%s: forbidden_imports[%d].except %q must be a repo-relative glob", rel, i, e)
			}
		}
		forbiddens = append(forbiddens, f)
	}
	return rel, layers, forbiddens, byName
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
	if language == "go" && isGoStdlib(spec) {
		for _, p := range packages {
			if p == "std" {
				return true
			}
		}
		return false
	}
	for _, p := range packages {
		if p == "std" {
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
// import 正则只在 mask 为真的起始位置生效，避免被注释或字符串中形似 import 的文本误报。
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

func (c *Checker) archCheckForbidden(source, spec string, forbids []archForbiddenImport) bool {
	reported := false
	for _, f := range forbids {
		if !archMatch(f.From, source) || !archForbiddenImportMatches(f.Import, spec) {
			continue
		}
		exempt := false
		for _, exc := range f.Except {
			if archMatch(exc, source) {
				exempt = true
				break
			}
		}
		if exempt {
			continue
		}
		c.rulef("dependencies-package", "contracts/platform/architecture/dependencies.yaml: %s imports %s (%s)", source, spec, f.Reason)
		reported = true
	}
	return reported
}

// checkArchitectureDependencies 校验 platform.architecture.dependencies。
func (c *Checker) checkArchitectureDependencies() {
	if c.skipCodeLayout {
		return
	}
	rel, layers, forbiddens, _ := c.loadArchDependencies()
	if rel == "" {
		return
	}
	ignores := c.archIgnorePatterns()
	allPaths, walkErr := archWalk(c.root, ignores)
	if walkErr != nil {
		c.rulef("dependencies-layer", "%s: walk repository: %v", rel, walkErr)
	}
	srcFiles := make([]string, 0)
	for _, p := range allPaths {
		if archLanguageForPath(p) != "" {
			srcFiles = append(srcFiles, p)
		}
	}
	fileLayer := map[string]string{}
	layerDirs := map[string]string{}
	multiMatched := map[string]bool{}
	for i, f := range forbiddens {
		fromMatched := false
		for _, p := range srcFiles {
			if archMatch(f.From, p) {
				fromMatched = true
				break
			}
		}
		if !fromMatched {
			c.rulef("dependencies-layer", "%s: forbidden_imports[%d].from %s matches no source file", rel, i, f.From)
		}
		for _, exc := range f.Except {
			matched := false
			for _, p := range srcFiles {
				if archMatch(exc, p) {
					matched = true
					break
				}
			}
			if !matched {
				c.rulef("dependencies-layer", "%s: forbidden_imports[%d].except %s matches no source file", rel, i, exc)
			}
		}
	}
	for _, file := range srcFiles {
		lang := archLanguageForPath(file)
		matches := make([]string, 0)
		for _, layer := range layers {
			if layer.Language == lang && archMatch(layer.In, file) && !archMatchAny(layer.Exclude, file) {
				matches = append(matches, layer.Name)
			}
		}
		if len(matches) == 0 {
			c.rulef("dependencies-coverage", "%s: source file %s is not covered by any layer", rel, file)
			continue
		}
		if len(matches) > 1 {
			multiMatched[file] = true
			c.rulef("dependencies-coverage", "%s: source file %s matches multiple layers: %s", rel, file, strings.Join(matches, ", "))
			continue
		}
		fileLayer[file] = matches[0]
		if lang == "go" {
			if prev, ok := layerDirs[path.Dir(file)]; ok && prev != matches[0] {
				c.rulef("dependencies-layer", "%s: Go package dir %s spans layers %s and %s", rel, path.Dir(file), prev, matches[0])
			}
			layerDirs[path.Dir(file)] = matches[0]
		}
	}
	layerByName := map[string]archLayer{}
	for _, l := range layers {
		layerByName[l.Name] = l
	}
	goMods := c.collectGoMods(allPaths)
	// 供 Go 内部包导入定位目标层：目录到层。
	goDirLayer := map[string]string{}
	for dir, l := range layerDirs {
		goDirLayer[dir] = l
	}

	for _, file := range srcFiles {
		sourceLayerName, ok := fileLayer[file]
		if !ok || multiMatched[file] {
			continue
		}
		sourceLayer := layerByName[sourceLayerName]
		imports, err := c.archImportsForFile(file, sourceLayer.Language)
		if err != nil {
			c.rulef("dependencies-layer", "%s: %s: parse imports: %v", rel, file, err)
			continue
		}
		for _, spec := range imports {
			if c.archCheckForbidden(file, spec, forbiddens) {
				continue
			}
			if sourceLayer.Language == "go" {
				modDir, mod, hasMod := goModFor(file, goMods)
				if hasMod && (spec == mod.Module || strings.HasPrefix(spec, mod.Module+"/")) {
					rest := strings.TrimPrefix(strings.TrimPrefix(spec, mod.Module), "/")
					targetDir := path.Join(modDir, rest)
					targetLayer, ok := goDirLayer[targetDir]
					if !ok {
						for _, l := range layers {
							if l.Language == "go" && archMatch(l.In, targetDir+"/_.go") && !archMatchAny(l.Exclude, targetDir+"/_.go") {
								targetLayer = l.Name
								break
							}
						}
					}
					if targetLayer == "" {
						c.rulef("dependencies-boundary", "%s: %s imports internal package %s which is not in any layer", rel, file, spec)
						continue
					}
					if targetLayer != sourceLayerName && !containsString(sourceLayer.MayUse, targetLayer) {
						c.rulef("dependencies-boundary", "%s: layer %s (%s) may not import layer %s (%s)", rel, sourceLayerName, file, targetLayer, spec)
					}
					continue
				}
				if isGoStdlib(spec) {
					if !archPackageAllowed(sourceLayer.Packages, spec, "go") {
						c.rulef("dependencies-package", "%s: layer %s (%s) may not import standard library package %s", rel, sourceLayerName, file, spec)
					}
					continue
				}
				if !archPackageAllowed(sourceLayer.Packages, spec, "go") {
					c.rulef("dependencies-package", "%s: layer %s (%s) may not import package %s; add it to layer.packages", rel, sourceLayerName, file, spec)
				}
				continue
			}
			// web
			if strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, "/") {
				target, ok := c.archResolveWebImport(file, spec)
				if !ok {
					c.rulef("dependencies-boundary", "%s: %s cannot resolve relative import %s", rel, file, spec)
					continue
				}
				if archLanguageForPath(target) == "" {
					continue // 样式/静态资源由资源规则约束
				}
				targetLayer, ok := fileLayer[target]
				if !ok {
					c.rulef("dependencies-boundary", "%s: %s relative import %s resolves to unlayered source %s", rel, file, spec, target)
					continue
				}
				if targetLayer != sourceLayerName && !containsString(sourceLayer.MayUse, targetLayer) {
					c.rulef("dependencies-boundary", "%s: layer %s (%s) may not import layer %s (%s)", rel, sourceLayerName, file, targetLayer, spec)
				}
				continue
			}
			if archPackageAllowed(sourceLayer.Packages, spec, "web") {
				continue
			}
			c.rulef("dependencies-package", "%s: layer %s (%s) may not import package %s; add it to layer.packages", rel, sourceLayerName, file, spec)
		}
	}
}
