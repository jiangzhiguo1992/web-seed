// platform_versions.go 校验 platform.versions：工具链、镜像与依赖库版本矩阵
// 与实际清单（go.mod / .nvmrc / package.json / Dockerfile / compose / CI）一致且无遗漏。
package check

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type archWebPackage struct {
	Name           string
	PackageManager string
	EnginesNode    string
	Deps           map[string]string
}

func parseWebPackage(file string) (archWebPackage, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return archWebPackage{}, err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return archWebPackage{}, err
	}
	pkg := archWebPackage{Deps: map[string]string{}}
	if s, ok := doc["name"].(string); ok {
		pkg.Name = s
	}
	if s, ok := doc["packageManager"].(string); ok {
		pkg.PackageManager = s
	}
	if eng, ok := doc["engines"].(map[string]any); ok {
		if s, ok := eng["node"].(string); ok {
			pkg.EnginesNode = s
		}
	}
	for _, section := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"} {
		deps, ok := doc[section].(map[string]any)
		if !ok {
			continue
		}
		for name, value := range deps {
			if s, ok := value.(string); ok {
				pkg.Deps[name] = s
			}
		}
	}
	return pkg, nil
}

func goVersionEqual(a, b string) bool {
	normalize := func(s string) []string {
		s = strings.TrimPrefix(strings.TrimSpace(s), "go")
		parts := strings.Split(s, ".")
		for len(parts) > 1 && (parts[len(parts)-1] == "0" || parts[len(parts)-1] == "") {
			parts = parts[:len(parts)-1]
		}
		return parts
	}
	pa, pb := normalize(a), normalize(b)
	if len(pa) != len(pb) {
		return false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return false
		}
	}
	return true
}

func (c *Checker) checkVersions() {
	if c.skipCodeLayout {
		return
	}
	versionsPath := filepath.Join(c.root, "contracts/platform/versions.yaml")
	doc, err := loadYAML(versionsPath)
	if err != nil {
		return
	}
	rel := relPath(c.root, versionsPath)
	ignores := c.archIgnorePatterns()
	allPaths, _ := archWalk(c.root, ignores)
	goMods := c.collectGoMods(allPaths)
	webPkgs := map[string]archWebPackage{}
	for _, p := range allPaths {
		if path.Base(p) != "package.json" {
			continue
		}
		pkg, err := parseWebPackage(filepath.Join(c.root, p))
		if err != nil {
			c.rulef("versions-library", "%s: parse %s: %v", rel, p, err)
			continue
		}
		webPkgs[p] = pkg
	}

	// ---- toolchains ----
	toolchains := map[string]map[string]any{}
	orderedToolchains := make([]string, 0)
	for _, raw := range asList(doc["toolchains"]) {
		item, _ := asMap(raw)
		name := stringValue(item["name"])
		if _, ok := toolchains[name]; ok {
			continue
		}
		toolchains[name] = item
		orderedToolchains = append(orderedToolchains, name)
	}
	for _, required := range []string{"go", "node", "pnpm"} {
		if _, ok := toolchains[required]; !ok {
			c.rulef("versions-toolchain", "%s: toolchains missing required toolchain %s", rel, required)
		}
	}
	for _, name := range orderedToolchains {
		item := toolchains[name]
		version := stringValue(item["version"])
		manifests := archStringList(item["manifests"])
		if version == "" || len(manifests) == 0 {
			continue
		}
		switch name {
		case "go":
			covered := map[string]bool{}
			for _, manifest := range manifests {
				covered[manifest] = true
				mod, ok := goMods[manifest]
				if !ok {
					c.rulef("versions-toolchain", "%s: go manifest %s is not a readable go.mod", rel, manifest)
					continue
				}
				if !goVersionEqual(mod.Go, version) {
					c.rulef("versions-toolchain", "%s: %s declares go %s, matrix says %s", rel, manifest, mod.Go, version)
				}
			}
			for _, modPath := range sortedGoModPaths(goMods) {
				if !covered[modPath] {
					c.rulef("versions-toolchain", "%s: %s is not listed in toolchains[go].manifests", rel, modPath)
				}
			}
		case "node":
			covered := map[string]bool{}
			for _, manifest := range manifests {
				covered[manifest] = true
				if path.Base(manifest) == ".nvmrc" {
					if strings.TrimSpace(readTextFile(filepath.Join(c.root, manifest))) != version {
						c.rulef("versions-toolchain", "%s: %s does not declare node %s", rel, manifest, version)
					}
					continue
				}
				pkg, ok := webPkgs[manifest]
				if !ok {
					c.rulef("versions-toolchain", "%s: node manifest %s is not .nvmrc or package.json", rel, manifest)
					continue
				}
				if pkg.EnginesNode == "" || !strings.Contains(pkg.EnginesNode, version) {
					c.rulef("versions-toolchain", "%s: %s engines.node %q does not declare node %s", rel, manifest, pkg.EnginesNode, version)
				}
			}
			if _, err := os.Stat(filepath.Join(c.root, ".nvmrc")); err == nil && !covered[".nvmrc"] {
				c.rulef("versions-toolchain", "%s: .nvmrc is not listed in toolchains[node].manifests", rel)
			}
			for _, p := range sortedWebPaths(webPkgs) {
				if webPkgs[p].EnginesNode != "" && !covered[p] {
					c.rulef("versions-toolchain", "%s: %s engines.node is not listed in toolchains[node].manifests", rel, p)
				}
			}
		case "pnpm":
			covered := map[string]bool{}
			for _, manifest := range manifests {
				covered[manifest] = true
				pkg, ok := webPkgs[manifest]
				if !ok {
					c.rulef("versions-toolchain", "%s: pnpm manifest %s is not a readable package.json", rel, manifest)
					continue
				}
				want := "pnpm@" + version
				if pkg.PackageManager != want && !strings.HasPrefix(pkg.PackageManager, want+"+") {
					c.rulef("versions-toolchain", "%s: %s packageManager %q does not declare pnpm@%s", rel, manifest, pkg.PackageManager, version)
				}
			}
			for _, p := range sortedWebPaths(webPkgs) {
				if webPkgs[p].PackageManager != "" && !covered[p] {
					c.rulef("versions-toolchain", "%s: %s packageManager is not listed in toolchains[pnpm].manifests", rel, p)
				}
			}
		default:
			c.rulef("versions-toolchain", "%s: unknown toolchain %s", rel, name)
		}
	}

	// ---- images ----
	imageEntries := map[string]string{} // "name:version" -> manifests joined
	for _, raw := range asList(doc["images"]) {
		item, _ := asMap(raw)
		name := stringValue(item["name"])
		version := stringValue(item["version"])
		if name == "" || version == "" {
			continue
		}
		ref := name + ":" + version
		imageEntries[ref] = ""
		manifests := archStringList(item["manifests"])
		if len(manifests) == 0 {
			c.rulef("versions-image", "%s: image %s has no manifests", rel, ref)
		}
		for _, manifest := range manifests {
			text := readTextFile(filepath.Join(c.root, manifest))
			if text == "" {
				c.rulef("versions-image", "%s: image manifest %s is not readable", rel, manifest)
				continue
			}
			if !strings.Contains(text, ref) {
				c.rulef("versions-image", "%s: %s does not reference %s", rel, manifest, ref)
			}
		}
	}
	reportedRefs := map[string]bool{}
	for _, p := range allPaths {
		base := path.Base(p)
		isDockerfile := base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.")
		isWorkflow := strings.HasPrefix(p, ".github/workflows/") && (strings.HasSuffix(p, ".yml") || strings.HasSuffix(p, ".yaml"))
		isDeployYAML := strings.HasPrefix(p, "deploys/") && (strings.HasSuffix(p, ".yml") || strings.HasSuffix(p, ".yaml"))
		if !isDockerfile && !isWorkflow && !isDeployYAML {
			continue
		}
		for _, ref := range collectImageRefs(filepath.Join(c.root, p), isDockerfile) {
			if ref == "scratch" {
				continue
			}
			if !strings.Contains(ref, ":") {
				if !reportedRefs[ref] {
					reportedRefs[ref] = true
					c.rulef("versions-image", "%s: image %s in %s has no explicit tag; pin it in platform.versions.images", rel, ref, p)
				}
				continue
			}
			if _, ok := imageEntries[ref]; !ok && !reportedRefs[ref] {
				reportedRefs[ref] = true
				name, version := archSplitImageRef(ref)
				c.rulef("versions-image", "%s: image %s in %s is not registered in platform.versions.images; 在 images 增加 { name: %q, version: %q, manifests: [%q] }", rel, ref, p, name, version, p)
			}
		}
	}

	// ---- libraries ----
	type libKey struct{ ecosystem, name, version, manifest string }
	covered := map[libKey]bool{}
	for _, raw := range asList(doc["libraries"]) {
		item, _ := asMap(raw)
		eco := stringValue(item["ecosystem"])
		name := stringValue(item["name"])
		version := stringValue(item["version"])
		manifests := archStringList(item["manifests"])
		if eco == "" || name == "" || version == "" {
			continue
		}
		for _, manifest := range manifests {
			covered[libKey{eco, name, version, manifest}] = true
			switch eco {
			case "go":
				mod, ok := goMods[manifest]
				if !ok {
					c.rulef("versions-library", "%s: %s manifest %s is not a readable go.mod", rel, name, manifest)
					continue
				}
				got, ok := mod.Requires[name]
				if !ok {
					c.rulef("versions-library", "%s: %s is not required by %s", rel, name, manifest)
					continue
				}
				if got != version {
					c.rulef("versions-library", "%s: %s in %s is %s, matrix says %s; 升级时同步该行 version 或回退 manifest", rel, name, manifest, got, version)
				}
			case "npm":
				pkg, ok := webPkgs[manifest]
				if !ok {
					c.rulef("versions-library", "%s: %s manifest %s is not a readable package.json", rel, name, manifest)
					continue
				}
				got, ok := pkg.Deps[name]
				if !ok {
					c.rulef("versions-library", "%s: %s is not declared by %s", rel, name, manifest)
					continue
				}
				if got != version {
					c.rulef("versions-library", "%s: %s in %s is %s, matrix says %s; 升级时同步该行 version 或回退 manifest", rel, name, manifest, got, version)
				}
			default:
				c.rulef("versions-library", "%s: library %s has unknown ecosystem %q", rel, name, eco)
			}
		}
	}
	// 清单完整性：go.mod 的 require 与 package.json 的非 workspace 依赖都必须被矩阵覆盖。
	for _, modPath := range sortedGoModPaths(goMods) {
		mod := goMods[modPath]
		names := make([]string, 0, len(mod.Requires))
		for n := range mod.Requires {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if !covered[libKey{"go", n, mod.Requires[n], modPath}] {
				c.rulef("versions-library", "%s: go.mod %s requires %s %s but platform.versions.libraries has no matching row; 在 libraries 增加 { ecosystem: go, name: %q, version: %q, manifests: [%q] }", rel, modPath, n, mod.Requires[n], n, mod.Requires[n], modPath)
			}
		}
	}
	for _, p := range sortedWebPaths(webPkgs) {
		pkg := webPkgs[p]
		names := make([]string, 0, len(pkg.Deps))
		for n := range pkg.Deps {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			v := pkg.Deps[n]
			if strings.HasPrefix(v, "workspace:") {
				continue
			}
			if !covered[libKey{"npm", n, v, p}] {
				c.rulef("versions-library", "%s: package.json %s declares %s %s but platform.versions.libraries has no matching row; 在 libraries 增加 { ecosystem: npm, name: %q, version: %q, manifests: [%q] }", rel, p, n, v, n, v, p)
			}
		}
	}

	// ---- architecture allowed packages must be versioned ----
	_, layers, _, _ := c.loadArchDependencies()
	for _, layer := range layers {
		for _, pkg := range layer.Packages {
			if pkg == "std" || strings.HasPrefix(pkg, "node:") || strings.HasPrefix(pkg, "@webseed/") {
				continue
			}
			found := false
			for _, raw := range asList(doc["libraries"]) {
				item, _ := asMap(raw)
				name := stringValue(item["name"])
				if pkg == name || strings.HasPrefix(pkg, name+"/") {
					found = true
					break
				}
			}
			if !found {
				c.rulef("versions-coverage", "%s: layer %s allows package %s but platform.versions.libraries has no version row; 在 libraries 登记对应版本行并把该包列入 manifests 声明", rel, layer.Name, pkg)
			}
		}
	}
}

// archSplitImageRef 把 name:tag 拆成 name 与 tag（按最后一个冒号）。
func archSplitImageRef(ref string) (string, string) {
	if i := strings.LastIndex(ref, ":"); i > 0 {
		return ref[:i], ref[i+1:]
	}
	return ref, ""
}

// VersionReport 返回版本矩阵摘要与 versions-* 漂移提示；供 make versions-report 与 CI 失败提示使用。
func VersionReport(root string) (string, []string) {
	versionsPath := filepath.Join(root, "contracts/platform/versions.yaml")
	doc, err := loadYAML(versionsPath)
	if err != nil {
		return "", []string{fmt.Sprintf("platform.versions: load %s: %v", versionsPath, err)}
	}
	var b strings.Builder
	b.WriteString("开发环境与依赖库版本矩阵（contracts/platform/versions.yaml）\n")
	toolchains := make([]string, 0)
	for _, raw := range asList(doc["toolchains"]) {
		item, _ := asMap(raw)
		toolchains = append(toolchains, fmt.Sprintf("%s %s", stringValue(item["name"]), stringValue(item["version"])))
	}
	images := make([]string, 0)
	for _, raw := range asList(doc["images"]) {
		item, _ := asMap(raw)
		images = append(images, fmt.Sprintf("%s:%s", stringValue(item["name"]), stringValue(item["version"])))
	}
	goLibs, npmLibs := 0, 0
	for _, raw := range asList(doc["libraries"]) {
		item, _ := asMap(raw)
		switch stringValue(item["ecosystem"]) {
		case "go":
			goLibs++
		case "npm":
			npmLibs++
		}
	}
	b.WriteString("工具链: " + strings.Join(toolchains, " · ") + "\n")
	b.WriteString("镜像: " + strings.Join(images, " · ") + "\n")
	b.WriteString(fmt.Sprintf("依赖库: %d 行（go %d / npm %d）\n", goLibs+npmLibs, goLibs, npmLibs))
	c := &Checker{root: root}
	c.checkVersions()
	hints := make([]string, 0)
	for _, e := range c.errs {
		if strings.Contains(e, "[versions-") {
			hints = append(hints, e)
		}
	}
	return b.String(), hints
}

func sortedGoModPaths(mods map[string]archGoMod) []string {
	out := make([]string, 0, len(mods))
	for p := range mods {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func sortedWebPaths(pkgs map[string]archWebPackage) []string {
	out := make([]string, 0, len(pkgs))
	for p := range pkgs {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func readTextFile(file string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	return string(b)
}

var imageLineRe = regexp.MustCompile(`(?m)^\s*image:\s*["']?([^\s"']+)`)

// collectImageRefs 返回 Dockerfile 的 FROM 引用，或 YAML 的 image: 引用。
func collectImageRefs(file string, dockerfile bool) []string {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	out := make([]string, 0)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if dockerfile {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(strings.ToUpper(trimmed), "FROM ") {
				continue
			}
			fields := strings.Fields(trimmed)
			if len(fields) < 2 {
				continue
			}
			ref := fields[1]
			if strings.HasPrefix(ref, "--") {
				if len(fields) < 3 {
					continue
				}
				ref = fields[2]
			}
			out = append(out, ref)
			continue
		}
		if m := imageLineRe.FindStringSubmatch(line); len(m) > 1 && !strings.Contains(m[1], "$") {
			out = append(out, m[1])
		}
	}
	return out
}
