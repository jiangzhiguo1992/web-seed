// platform_versions.go 校验 platform.versions：全仓外部版本矩阵
// （工具链 / 宿主工具 / 镜像 dockers / 服务引擎 / 契约规范 / 依赖库）
// 与实际 manifest、部署资产、工作流、数据存储契约一致且无遗漏。
package check

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/fs"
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

// nodeEngineDeclares 判断 engines.node 范围里是否把 version 声明为独立版本号：
// 前面不能是数字或点（避免 >=126、>=2.26 误判），后面不能紧跟数字
// （允许 >=26、^26.0.0 等写法）。
func nodeEngineDeclares(nodeRange, version string) bool {
	if nodeRange == "" || version == "" {
		return false
	}
	for start := 0; start < len(nodeRange); {
		i := strings.Index(nodeRange[start:], version)
		if i < 0 {
			return false
		}
		i += start
		end := i + len(version)
		beforeOK := i == 0 || !isDigitOrDot(nodeRange[i-1])
		afterOK := end == len(nodeRange) || !isASCIIDigit(nodeRange[end])
		if beforeOK && afterOK {
			return true
		}
		start = i + 1
	}
	return false
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isDigitOrDot(b byte) bool {
	return isASCIIDigit(b) || b == '.'
}

// versionsManifestGroup 把 manifest 的前两段目录转成 libraries 分组键（apps/api → apps.api）。
// 少于两段目录的 manifest 无法归属分组，返回空串由调用方报错。
func versionsManifestGroup(manifest string) string {
	parts := strings.Split(manifest, "/")
	if len(parts) < 3 {
		return ""
	}
	return parts[0] + "." + parts[1]
}

// versionsManifestKind 从 manifest 文件名推导依赖类型（go/npm）；契约不声明该字段。
func versionsManifestKind(manifest string) string {
	switch path.Base(manifest) {
	case "go.mod":
		return "go"
	case "package.json":
		return "npm"
	}
	return ""
}

func versionsLibraryHint(group, source, version, manifest string) string {
	return fmt.Sprintf("在 libraries.%s 增加条目（source=%s version=%s manifests 含 %s，并补齐 id、description 与 forbidden）", group, source, version, manifest)
}

type versionsDocker struct {
	OwnerKind       string
	OwnerID         string
	ID              string
	Version         string
	VersionIsString bool
}

// versionsDockers 汇总 toolchains/tools/services/third_parties 条目上的 dockers 映射。
func versionsDockers(doc map[string]any) []versionsDocker {
	out := make([]versionsDocker, 0)
	for _, kind := range []string{"toolchains", "tools", "services", "third_parties"} {
		for _, raw := range asList(doc[kind]) {
			item, _ := asMap(raw)
			ownerID := stringValue(item["id"])
			dockers, _ := asMap(item["dockers"])
			for _, id := range sortedMapKeys(dockers) {
				version, ok := dockers[id].(string)
				out = append(out, versionsDocker{
					OwnerKind:       kind,
					OwnerID:         ownerID,
					ID:              id,
					Version:         version,
					VersionIsString: ok,
				})
			}
		}
	}
	return out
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
	allPaths := repoManifestFiles(c.root)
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

	c.checkVersionsToolchains(rel, doc, allPaths, goMods, webPkgs)
	c.checkVersionsTools(rel, doc)
	c.checkVersionsImages(rel, doc, allPaths)
	c.checkVersionsServices(rel, doc)
	c.checkVersionsThirdParties(rel, doc)
	c.checkVersionsSpecs(rel, doc)
	c.checkVersionsLibraries(rel, doc, goMods, webPkgs)
}

func (c *Checker) checkVersionsToolchains(rel string, doc map[string]any, allPaths []string, goMods map[string]archGoMod, webPkgs map[string]archWebPackage) {
	toolchains := map[string]map[string]any{}
	orderedToolchains := make([]string, 0)
	for _, raw := range asList(doc["toolchains"]) {
		item, _ := asMap(raw)
		id := stringValue(item["id"])
		if _, ok := toolchains[id]; ok {
			c.rulef("versions-toolchain", "%s: duplicate toolchain id %s", rel, id)
			continue
		}
		toolchains[id] = item
		orderedToolchains = append(orderedToolchains, id)
	}
	for _, required := range []string{"go", "node", "pnpm"} {
		if _, ok := toolchains[required]; !ok {
			c.rulef("versions-toolchain", "%s: toolchains missing required toolchain %s", rel, required)
		}
	}
	for _, id := range orderedToolchains {
		item := toolchains[id]
		version := stringValue(item["version"])
		manifests := archStringList(item["manifests"])
		if version == "" || len(manifests) == 0 {
			continue
		}
		switch id {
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
				if !nodeEngineDeclares(pkg.EnginesNode, version) {
					c.rulef("versions-toolchain", "%s: %s engines.node %q does not declare node %s", rel, manifest, pkg.EnginesNode, version)
				}
			}
			for _, p := range allPaths {
				if path.Base(p) == ".nvmrc" && !covered[p] {
					c.rulef("versions-toolchain", "%s: %s is not listed in toolchains[node].manifests", rel, p)
				}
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
			for _, manifest := range manifests {
				if info, err := os.Stat(filepath.Join(c.root, manifest)); err != nil || info.IsDir() {
					c.rulef("versions-toolchain", "%s: toolchain %s manifest %s is not a readable file", rel, id, manifest)
				}
			}
		}
	}
}

var toolVersionRe = regexp.MustCompile(`^\d+(\.\d+){1,2}$`)

func (c *Checker) checkVersionsTools(rel string, doc map[string]any) {
	seen := map[string]bool{}
	for _, raw := range asList(doc["tools"]) {
		item, _ := asMap(raw)
		id := stringValue(item["id"])
		if id == "" {
			continue
		}
		if seen[id] {
			c.rulef("versions-tool", "%s: duplicate tool %s", rel, id)
		}
		seen[id] = true
		version := stringValue(item["version"])
		if version == "" {
			c.rulef("versions-tool", "%s: tool %s has no version", rel, id)
		} else if !toolVersionRe.MatchString(version) {
			c.rulef("versions-tool", "%s: tool %s version %q must be a numeric dotted version", rel, id, version)
		}
		manifests := archStringList(item["manifests"])
		if len(manifests) == 0 {
			c.rulef("versions-tool", "%s: tool %s has no manifests", rel, id)
		}
		for _, manifest := range manifests {
			if info, err := os.Stat(filepath.Join(c.root, manifest)); err != nil || info.IsDir() {
				c.rulef("versions-tool", "%s: tool %s manifest %s is not a readable file", rel, id, manifest)
			}
		}
	}
	for _, required := range []string{"docker", "docker_compose", "nginx"} {
		if !seen[required] {
			c.rulef("versions-tool", "%s: tools missing required tool %s", rel, required)
		}
	}
}

func (c *Checker) checkVersionsImages(rel string, doc map[string]any, allPaths []string) {
	dockers := versionsDockers(doc)
	registered := map[string]bool{} // "id:version" -> registered
	byID := map[string]string{}
	for _, docker := range dockers {
		// 空 key 与非字符串值由 meta 的 key_patterns / type 校验报 schema.*，这里不重复。
		if docker.ID == "" || !docker.VersionIsString {
			continue
		}
		if docker.Version == "" {
			where := docker.OwnerKind + "." + docker.OwnerID
			c.rulef("versions-image", "%s: %s.dockers image %s requires a non-empty tag", rel, where, docker.ID)
			continue
		}
		ref := docker.ID + ":" + docker.Version
		if prev, ok := byID[docker.ID]; ok {
			c.rulef("versions-image", "%s: docker image id %s is declared more than once (%s and %s)", rel, docker.ID, prev, ref)
			continue
		}
		if registered[ref] {
			c.rulef("versions-image", "%s: duplicate docker image entry %s", rel, ref)
			continue
		}
		byID[docker.ID] = ref
		registered[ref] = true
	}
	used := map[string]bool{}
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
					c.rulef("versions-image", "%s: image %s in %s has no explicit tag; pin it in the owning item's dockers", rel, ref, p)
				}
				continue
			}
			if !registered[ref] {
				if !reportedRefs[ref] {
					reportedRefs[ref] = true
					name, version := archSplitImageRef(ref)
					c.rulef("versions-image", "%s: image %s in %s is not registered in platform.versions.*.dockers; 在所属 toolchains/tools/services/third_parties 条目增加 dockers: { %s: %s }", rel, ref, p, name, version)
				}
				continue
			}
			used[ref] = true
		}
	}
	for _, docker := range dockers {
		if docker.ID == "" || !docker.VersionIsString || docker.Version == "" {
			continue
		}
		ref := docker.ID + ":" + docker.Version
		if !used[ref] {
			c.rulef("versions-image", "%s: docker image %s on %s.%s is not referenced by any Dockerfile FROM / deploys / workflow image reference", rel, ref, docker.OwnerKind, docker.OwnerID)
		}
	}
}

func (c *Checker) checkVersionsServices(rel string, doc map[string]any) {
	type serviceEntry struct {
		ID        string
		Version   string
		Manifests []string
	}
	storagePath := filepath.Join(c.root, "contracts/data/storage.yaml")
	storageDoc, storageErr := loadYAML(storagePath)
	supportedEngines := make([]string, 0)
	supportedCaches := make([]string, 0)
	engineSet := map[string]bool{}
	cacheSet := map[string]bool{}
	if storageErr == nil {
		supportedEngines = archStringList(storageDoc["supported_engines"])
		supportedCaches = archStringList(storageDoc["supported_cache_engines"])
		for _, engine := range supportedEngines {
			engineSet[engine] = true
		}
		for _, engine := range supportedCaches {
			cacheSet[engine] = true
		}
	}
	allDockers := versionsDockers(doc)
	byID := map[string]serviceEntry{}
	for _, raw := range asList(doc["services"]) {
		item, _ := asMap(raw)
		svc := serviceEntry{
			ID:        stringValue(item["id"]),
			Version:   stringValue(item["version"]),
			Manifests: archStringList(item["manifests"]),
		}
		if svc.ID == "" {
			continue
		}
		if _, dup := byID[svc.ID]; dup {
			c.rulef("versions-service", "%s: duplicate service id %s", rel, svc.ID)
			continue
		}
		if svc.Version == "" || !versionNumberRe.MatchString(svc.Version) {
			c.rulef("versions-service", "%s: service %s version %q must be a numeric version (e.g. 17 or 17.2)", rel, svc.ID, svc.Version)
		}
		if len(svc.Manifests) == 0 {
			c.rulef("versions-service", "%s: service %s has no manifests", rel, svc.ID)
		}
		for _, manifest := range svc.Manifests {
			text := readTextFile(filepath.Join(c.root, manifest))
			if text == "" {
				c.rulef("versions-service", "%s: service %s manifest %s is not readable", rel, svc.ID, manifest)
				continue
			}
			if !strings.Contains(text, svc.ID) {
				c.rulef("versions-service", "%s: service %s manifest %s does not mention %s", rel, svc.ID, manifest, svc.ID)
			}
		}
		matchedImages := 0
		dockers, _ := asMap(item["dockers"])
		for _, imageID := range sortedMapKeys(dockers) {
			if path.Base(imageID) != svc.ID {
				continue
			}
			matchedImages++
			if svc.Version == "" {
				continue
			}
			if tag := stringValue(dockers[imageID]); !serviceImageTagMatches(svc.Version, tag) {
				c.rulef("versions-service", "%s: docker %s:%s tag does not match service %s version %s", rel, imageID, tag, svc.ID, svc.Version)
			}
		}
		for _, image := range allDockers {
			if path.Base(image.ID) != svc.ID || svc.Version == "" {
				continue
			}
			if !serviceImageTagMatches(svc.Version, image.Version) {
				c.rulef("versions-service", "%s: docker %s:%s tag does not match service %s version %s", rel, image.ID, image.Version, svc.ID, svc.Version)
			}
		}
		if (engineSet[svc.ID] || cacheSet[svc.ID]) && matchedImages == 0 {
			c.rulef("versions-service", "%s: service %s has no container image in its dockers (id basename %s)", rel, svc.ID, svc.ID)
		}
		byID[svc.ID] = svc
	}

	if storageErr != nil {
		return
	}
	for _, engine := range supportedEngines {
		if _, ok := byID[engine]; !ok {
			c.rulef("versions-service", "%s: data storage engine %s is not registered in platform.versions.services", rel, engine)
		}
	}
	for _, engine := range supportedCaches {
		if _, ok := byID[engine]; !ok {
			c.rulef("versions-service", "%s: data cache engine %s is not registered in platform.versions.services", rel, engine)
		}
	}
}

var versionNumberRe = regexp.MustCompile(`^\d+(\.\d+){0,2}$`)

// checkVersionsThirdParties 校验托管第三方服务集成：
// 与 platform.versions.services（自建/可部署的外部运行时引擎）分离，不要求容器镜像；
// data.storage.supported_object_engines 的每个引擎必须在此以 object_storage 类别登记。
func (c *Checker) checkVersionsThirdParties(rel string, doc map[string]any) {
	type thirdParty struct {
		ID        string
		Version   string
		Manifests []string
	}
	byID := map[string]thirdParty{}
	for _, raw := range asList(doc["third_parties"]) {
		item, _ := asMap(raw)
		p := thirdParty{
			ID:        stringValue(item["id"]),
			Version:   stringValue(item["version"]),
			Manifests: archStringList(item["manifests"]),
		}
		if p.ID == "" {
			continue
		}
		if _, dup := byID[p.ID]; dup {
			c.rulef("versions-third-party", "%s: duplicate third-party id %s", rel, p.ID)
			continue
		}
		if p.Version == "" || !versionNumberRe.MatchString(p.Version) {
			c.rulef("versions-third-party", "%s: third-party %s version %q must be a numeric version (e.g. 7 or 1.0)", rel, p.ID, p.Version)
		}
		if len(p.Manifests) == 0 {
			c.rulef("versions-third-party", "%s: third-party %s has no manifests", rel, p.ID)
		}
		for _, manifest := range p.Manifests {
			text := readTextFile(filepath.Join(c.root, manifest))
			if text == "" {
				c.rulef("versions-third-party", "%s: third-party %s manifest %s is not readable", rel, p.ID, manifest)
				continue
			}
			if !strings.Contains(text, p.ID) {
				c.rulef("versions-third-party", "%s: third-party %s manifest %s does not mention %s", rel, p.ID, manifest, p.ID)
			}
		}
		byID[p.ID] = p
	}
	for _, raw := range asList(doc["services"]) {
		item, _ := asMap(raw)
		id := stringValue(item["id"])
		if _, ok := byID[id]; ok {
			c.rulef("versions-third-party", "%s: third-party %s must not also be registered in services", rel, id)
		}
	}
	storageDoc, storageErr := loadYAML(filepath.Join(c.root, "contracts/data/storage.yaml"))
	if storageErr != nil {
		return
	}
	for _, engine := range archStringList(storageDoc["supported_object_engines"]) {
		if _, ok := byID[engine]; !ok {
			c.rulef("versions-third-party", "%s: data object storage engine %s is not registered in platform.versions.third_parties", rel, engine)
		}
	}
}

// serviceImageTagMatches 判断镜像 tag 是否落在服务引擎版本线上：
// tag 等于 version，或 version 后紧跟版本/发行版分隔符（如 17-alpine、17.2-alpine）。
func serviceImageTagMatches(version, tag string) bool {
	if version == "" || tag == "" {
		return false
	}
	if tag == version {
		return true
	}
	if !strings.HasPrefix(tag, version) {
		return false
	}
	rest := tag[len(version):]
	return strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, "_") || strings.HasPrefix(rest, "+")
}

func (c *Checker) checkVersionsSpecs(rel string, doc map[string]any) {
	seen := map[string]bool{}
	for _, raw := range asList(doc["specs"]) {
		item, _ := asMap(raw)
		id := stringValue(item["id"])
		version := stringValue(item["version"])
		if id == "" {
			continue
		}
		if seen[id] {
			c.rulef("versions-spec", "%s: duplicate spec %s", rel, id)
			continue
		}
		seen[id] = true
		if id != "openapi" {
			c.rulef("versions-spec", "%s: unknown spec %s (no generator consumes it)", rel, id)
			continue
		}
		if version != "3.1.0" {
			c.rulef("versions-spec", "%s: openapi version %q must be 3.1.0", rel, version)
		}
	}
	if !seen["openapi"] {
		c.rulef("versions-spec", "%s: specs missing required spec openapi", rel)
	}
}

func (c *Checker) checkVersionsLibraries(rel string, doc map[string]any, goMods map[string]archGoMod, webPkgs map[string]archWebPackage) {
	type libKey struct{ group, kind, source, version, manifest string }
	covered := map[libKey]bool{}
	libGroups, _ := asMap(doc["libraries"])
	knownGroups := map[string]bool{}
	requiredGroups := map[string]bool{}
	for _, modPath := range sortedGoModPaths(goMods) {
		if !strings.HasPrefix(modPath, "apps/") {
			continue
		}
		group := versionsManifestGroup(modPath)
		if group == "" {
			continue
		}
		knownGroups[group] = true
		if len(goMods[modPath].Requires) > 0 {
			requiredGroups[group] = true
		}
	}
	for _, p := range sortedWebPaths(webPkgs) {
		if !strings.HasPrefix(p, "apps/") {
			continue
		}
		group := versionsManifestGroup(p)
		if group == "" {
			continue
		}
		knownGroups[group] = true
		for _, v := range webPkgs[p].Deps {
			if !strings.HasPrefix(v, "workspace:") {
				requiredGroups[group] = true
				break
			}
		}
	}
	for _, group := range sortedKeys(requiredGroups) {
		if _, ok := libGroups[group]; !ok {
			c.rulef("versions-library", "%s: libraries missing group %s (derived from go.mod/package.json paths)", rel, group)
		}
	}
	for _, group := range sortedMapKeys(libGroups) {
		if !strings.HasPrefix(group, "apps.") {
			c.rulef("versions-library", "%s: libraries may only declare apps.<app> groups, got %s", rel, group)
			continue
		}
		if !knownGroups[group] {
			c.rulef("versions-library", "%s: libraries has group %s but no go.mod/package.json lives under %s", rel, group, strings.Replace(group, ".", "/", 1))
		}
		ids := map[string]bool{}
		for _, raw := range asList(libGroups[group]) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if id != "" {
				if ids[id] {
					c.rulef("versions-library", "%s: libraries.%s duplicate library id %s", rel, group, id)
				}
				ids[id] = true
			}
			source := stringValue(item["source"])
			version := stringValue(item["version"])
			manifests := archStringList(item["manifests"])
			if source == "" || version == "" {
				continue
			}
			itemKind := ""
			for _, manifest := range manifests {
				manifestGroup := versionsManifestGroup(manifest)
				if manifestGroup != group {
					c.rulef("versions-library", "%s: libraries.%s library %s manifest %s belongs to group %s, not %s", rel, group, source, manifest, manifestGroup, group)
					continue
				}
				kind := versionsManifestKind(manifest)
				if kind == "" {
					c.rulef("versions-library", "%s: libraries.%s library %s manifest %s must be go.mod or package.json", rel, group, source, manifest)
					continue
				}
				if itemKind == "" {
					itemKind = kind
				} else if itemKind != kind {
					c.rulef("versions-library", "%s: libraries.%s library %s mixes go and npm manifests", rel, group, source)
					continue
				}
				covered[libKey{group, kind, source, version, manifest}] = true
				switch kind {
				case "go":
					mod, ok := goMods[manifest]
					if !ok {
						c.rulef("versions-library", "%s: %s manifest %s is not a readable go.mod", rel, source, manifest)
						continue
					}
					got, ok := mod.Requires[source]
					if !ok {
						c.rulef("versions-library", "%s: %s is not required by %s", rel, source, manifest)
						continue
					}
					if got != version {
						c.rulef("versions-library", "%s: %s in %s is %s, matrix says %s; 升级时同步该行 version 或回退 manifest", rel, source, manifest, got, version)
					}
				case "npm":
					pkg, ok := webPkgs[manifest]
					if !ok {
						c.rulef("versions-library", "%s: %s manifest %s is not a readable package.json", rel, source, manifest)
						continue
					}
					got, ok := pkg.Deps[source]
					if !ok {
						c.rulef("versions-library", "%s: %s is not declared by %s", rel, source, manifest)
						continue
					}
					if got != version {
						c.rulef("versions-library", "%s: %s in %s is %s, matrix says %s; 升级时同步该行 version 或回退 manifest", rel, source, manifest, got, version)
					}
				}
			}
		}
	}
	// 清单完整性：go.mod 的 require 与 package.json 的非 workspace 依赖都必须被矩阵覆盖。
	for _, modPath := range sortedGoModPaths(goMods) {
		if !strings.HasPrefix(modPath, "apps/") {
			continue
		}
		mod := goMods[modPath]
		names := make([]string, 0, len(mod.Requires))
		for n := range mod.Requires {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			group := versionsManifestGroup(modPath)
			if group == "" {
				c.rulef("versions-library", "%s: go.mod %s must live under <root>/<subdir>/ to map to a libraries group", rel, modPath)
				continue
			}
			if !covered[libKey{group, "go", n, mod.Requires[n], modPath}] {
				c.rulef("versions-library", "%s: go.mod %s requires %s %s but platform.versions.libraries.%s has no matching row; %s", rel, modPath, n, mod.Requires[n], group, versionsLibraryHint(group, n, mod.Requires[n], modPath))
			}
		}
	}
	for _, p := range sortedWebPaths(webPkgs) {
		if !strings.HasPrefix(p, "apps/") {
			continue
		}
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
			group := versionsManifestGroup(p)
			if group == "" {
				c.rulef("versions-library", "%s: package.json %s must live under <root>/<subdir>/ to map to a libraries group", rel, p)
				continue
			}
			if !covered[libKey{group, "npm", n, v, p}] {
				c.rulef("versions-library", "%s: package.json %s declares %s %s but platform.versions.libraries.%s has no matching row; %s", rel, p, n, v, group, versionsLibraryHint(group, n, v, p))
			}
		}
	}
}

// repoManifestFiles 返回版本矩阵需要覆盖的全仓清单/部署文件。
// platform.versions 独立于 platform.architecture 的 apps-only 源码树，不能被后者裁剪。
func repoManifestFiles(root string) []string {
	out := make([]string, 0)
	skipDirs := map[string]bool{
		".git": true, "node_modules": true, "dist": true, "build": true, "coverage": true,
		"test-results": true, "playwright-report": true, ".vite": true, ".cache": true,
		".idea": true, ".playwright-mcp": true, ".ruff_cache": true,
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, e := filepath.Rel(root, p)
		if e != nil || rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		base := path.Base(rel)
		if base == ".DS_Store" || base == ".gitkeep" || strings.HasSuffix(base, ".tsbuildinfo") || strings.HasSuffix(base, ".out") {
			return nil
		}
		out = append(out, rel)
		return nil
	})
	sort.Strings(out)
	return out
}

// archSplitImageRef 把 id:tag 拆成 id 与 tag（按最后一个冒号）。
func archSplitImageRef(ref string) (string, string) {
	if i := strings.LastIndex(ref, ":"); i > 0 {
		return ref[:i], ref[i+1:]
	}
	return ref, ""
}

// VersionTool 是宿主工具最低版本声明（供 versions_report -check-tools 使用）。
type VersionTool struct {
	ID      string
	Version string
}

// LoadVersionTools 读取 platform.versions.tools 的最低版本声明。
func LoadVersionTools(root string) ([]VersionTool, error) {
	versionsPath := filepath.Join(root, "contracts/platform/versions.yaml")
	doc, err := loadYAML(versionsPath)
	if err != nil {
		return nil, err
	}
	out := make([]VersionTool, 0)
	for _, raw := range asList(doc["tools"]) {
		item, _ := asMap(raw)
		id := stringValue(item["id"])
		version := stringValue(item["version"])
		if id == "" || version == "" {
			continue
		}
		// 声明 dockers 的条目是容器化工具（如 nginx），不是宿主 CLI，不参与 -check-tools。
		if dockers, _ := asMap(item["dockers"]); len(dockers) > 0 {
			continue
		}
		out = append(out, VersionTool{ID: id, Version: version})
	}
	return out, nil
}

// VersionReport 返回版本矩阵摘要与 versions-* 漂移提示；供 make versions-report 与 CI 失败提示使用。
func VersionReport(root string) (string, []string) {
	versionsPath := filepath.Join(root, "contracts/platform/versions.yaml")
	doc, err := loadYAML(versionsPath)
	if err != nil {
		return "", []string{fmt.Sprintf("platform.versions: load %s: %v", versionsPath, err)}
	}
	var b strings.Builder
	b.WriteString("全仓外部版本矩阵（contracts/platform/versions.yaml）\n")
	toolchains := make([]string, 0)
	for _, raw := range asList(doc["toolchains"]) {
		item, _ := asMap(raw)
		toolchains = append(toolchains, fmt.Sprintf("%s %s", stringValue(item["id"]), stringValue(item["version"])))
	}
	tools := make([]string, 0)
	for _, raw := range asList(doc["tools"]) {
		item, _ := asMap(raw)
		tools = append(tools, fmt.Sprintf("%s >=%s", stringValue(item["id"]), stringValue(item["version"])))
	}
	images := make([]string, 0)
	for _, docker := range versionsDockers(doc) {
		images = append(images, fmt.Sprintf("%s:%s", docker.ID, docker.Version))
	}
	services := make([]string, 0)
	for _, raw := range asList(doc["services"]) {
		item, _ := asMap(raw)
		services = append(services, fmt.Sprintf("%s %s", stringValue(item["id"]), stringValue(item["version"])))
	}
	thirdParties := make([]string, 0)
	for _, raw := range asList(doc["third_parties"]) {
		item, _ := asMap(raw)
		thirdParties = append(thirdParties, fmt.Sprintf("%s %s", stringValue(item["id"]), stringValue(item["version"])))
	}
	specs := make([]string, 0)
	for _, raw := range asList(doc["specs"]) {
		item, _ := asMap(raw)
		specs = append(specs, fmt.Sprintf("%s %s", stringValue(item["id"]), stringValue(item["version"])))
	}
	libGroups, _ := asMap(doc["libraries"])
	groupCounts := make([]string, 0, len(libGroups))
	totalLibs := 0
	for _, group := range sortedMapKeys(libGroups) {
		count := len(asList(libGroups[group]))
		totalLibs += count
		groupCounts = append(groupCounts, fmt.Sprintf("%s %d", group, count))
	}
	if len(groupCounts) == 0 {
		groupCounts = append(groupCounts, "无")
	}
	b.WriteString("工具链: " + strings.Join(toolchains, " · ") + "\n")
	b.WriteString("工具: " + strings.Join(tools, " · ") + "\n")
	b.WriteString("镜像: " + strings.Join(images, " · ") + "\n")
	b.WriteString("服务引擎: " + strings.Join(services, " · ") + "\n")
	b.WriteString("第三方服务: " + strings.Join(thirdParties, " · ") + "\n")
	b.WriteString("契约规范: " + strings.Join(specs, " · ") + "\n")
	b.WriteString(fmt.Sprintf("依赖库: %d 行（%s）\n", totalLibs, strings.Join(groupCounts, " / ")))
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
