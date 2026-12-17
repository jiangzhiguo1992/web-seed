// platform_versions.go 校验 platform.versions：全仓外部版本矩阵
// （工具链 / 宿主工具 / 镜像 / 服务引擎 / CI 动作 / 契约规范 / 依赖库）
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

	"go.yaml.in/yaml/v4"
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

type versionsImage struct {
	ID        string
	Version   string
	Manifests []string
}

func versionsImages(doc map[string]any) []versionsImage {
	out := make([]versionsImage, 0)
	for _, raw := range asList(doc["images"]) {
		item, _ := asMap(raw)
		out = append(out, versionsImage{
			ID:        stringValue(item["id"]),
			Version:   stringValue(item["version"]),
			Manifests: archStringList(item["manifests"]),
		})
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
	c.checkVersionsActions(rel, doc, allPaths)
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
				if pkg.EnginesNode == "" || !strings.Contains(pkg.EnginesNode, version) {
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
			c.rulef("versions-toolchain", "%s: unknown toolchain %s", rel, id)
		}
	}
}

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
		switch id {
		case "docker", "docker_compose":
		default:
			c.rulef("versions-tool", "%s: unknown tool %s", rel, id)
		}
		if stringValue(item["min_version"]) == "" {
			c.rulef("versions-tool", "%s: tool %s has no min_version", rel, id)
		}
		manifests := archStringList(item["manifests"])
		if len(manifests) == 0 {
			c.rulef("versions-tool", "%s: tool %s has no manifests", rel, id)
		}
		for _, manifest := range manifests {
			if _, err := os.Stat(filepath.Join(c.root, manifest)); err != nil {
				c.rulef("versions-tool", "%s: tool %s manifest %s is not readable", rel, id, manifest)
			}
		}
	}
	for _, required := range []string{"docker", "docker_compose"} {
		if !seen[required] {
			c.rulef("versions-tool", "%s: tools missing required tool %s", rel, required)
		}
	}
}

func (c *Checker) checkVersionsImages(rel string, doc map[string]any, allPaths []string) {
	imageEntries := map[string]bool{} // "id:version" -> registered
	for _, image := range versionsImages(doc) {
		if image.ID == "" || image.Version == "" {
			continue
		}
		ref := image.ID + ":" + image.Version
		imageEntries[ref] = true
		if len(image.Manifests) == 0 {
			c.rulef("versions-image", "%s: image %s has no manifests", rel, ref)
		}
		for _, manifest := range image.Manifests {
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
			if !imageEntries[ref] && !reportedRefs[ref] {
				reportedRefs[ref] = true
				name, version := archSplitImageRef(ref)
				c.rulef("versions-image", "%s: image %s in %s is not registered in platform.versions.images; 在 images 增加 { id: %s, description: <用途≤20字>, version: %s, manifests: 含 %q }", rel, ref, p, name, version, p)
			}
		}
	}
}

func (c *Checker) checkVersionsServices(rel string, doc map[string]any) {
	type serviceEntry struct {
		ID        string
		Kind      string
		Version   string
		Manifests []string
	}
	images := versionsImages(doc)
	services := make([]serviceEntry, 0)
	byID := map[string]serviceEntry{}
	for _, raw := range asList(doc["services"]) {
		item, _ := asMap(raw)
		svc := serviceEntry{
			ID:        stringValue(item["id"]),
			Kind:      stringValue(item["kind"]),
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
		switch svc.Kind {
		case "database", "cache", "message_queue", "object_storage", "search", "telemetry":
		default:
			c.rulef("versions-service", "%s: service %s has unknown kind %q", rel, svc.ID, svc.Kind)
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
		for _, image := range images {
			if path.Base(image.ID) != svc.ID {
				continue
			}
			matchedImages++
			if svc.Version == "" {
				continue
			}
			if image.Version != svc.Version && !strings.HasPrefix(image.Version, svc.Version+"-") {
				c.rulef("versions-service", "%s: image %s:%s tag does not match service %s version %s", rel, image.ID, image.Version, svc.ID, svc.Version)
			}
		}
		if (svc.Kind == "database" || svc.Kind == "cache") && matchedImages == 0 {
			c.rulef("versions-service", "%s: service %s has no container image in platform.versions.images (id basename %s)", rel, svc.ID, svc.ID)
		}
		services = append(services, svc)
		byID[svc.ID] = svc
	}

	storagePath := filepath.Join(c.root, "contracts/data/storage.yaml")
	storageDoc, err := loadYAML(storagePath)
	if err != nil {
		return
	}
	storageRel := relPath(c.root, storagePath)
	supportedEngines := archStringList(storageDoc["supported_engines"])
	supportedCaches := archStringList(storageDoc["supported_cache_engines"])
	engineSet := map[string]bool{}
	for _, engine := range supportedEngines {
		engineSet[engine] = true
		svc, ok := byID[engine]
		if !ok {
			c.rulef("versions-service", "%s: data storage engine %s is not registered in platform.versions.services", rel, engine)
			continue
		}
		if svc.Kind != "database" {
			c.rulef("versions-service", "%s: data storage engine %s is registered with kind %s, want database (%s)", rel, engine, svc.Kind, storageRel)
		}
	}
	cacheSet := map[string]bool{}
	for _, engine := range supportedCaches {
		cacheSet[engine] = true
		svc, ok := byID[engine]
		if !ok {
			c.rulef("versions-service", "%s: data cache engine %s is not registered in platform.versions.services", rel, engine)
			continue
		}
		if svc.Kind != "cache" {
			c.rulef("versions-service", "%s: data cache engine %s is registered with kind %s, want cache (%s)", rel, engine, svc.Kind, storageRel)
		}
	}
	for _, svc := range services {
		switch svc.Kind {
		case "database":
			if !engineSet[svc.ID] {
				c.rulef("versions-service", "%s: database service %s is not listed in data.storage.supported_engines", rel, svc.ID)
			}
		case "cache":
			if !cacheSet[svc.ID] {
				c.rulef("versions-service", "%s: cache service %s is not listed in data.storage.supported_cache_engines", rel, svc.ID)
			}
		}
	}
}

var versionNumberRe = regexp.MustCompile(`^\d+(\.\d+){0,2}$`)

// versionsWorkflowUses 返回工作流文件中所有 uses 标量的值（按文档顺序）。
func versionsWorkflowUses(file string) ([]string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var node yaml.Node
	if err := yaml.Unmarshal(raw, &node); err != nil {
		return nil, err
	}
	out := make([]string, 0)
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n == nil {
			return
		}
		switch n.Kind {
		case yaml.DocumentNode, yaml.SequenceNode:
			for _, child := range n.Content {
				walk(child)
			}
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				key, value := n.Content[i], n.Content[i+1]
				if key.Value == "uses" && value.Kind == yaml.ScalarNode {
					out = append(out, strings.TrimSpace(value.Value))
					continue
				}
				walk(value)
			}
		}
	}
	walk(&node)
	return out, nil
}

func (c *Checker) checkVersionsActions(rel string, doc map[string]any, allPaths []string) {
	type actionEntry struct {
		ID        string
		Version   string
		Manifests []string
	}
	type actionUse struct {
		ID      string
		Version string
		File    string
	}
	workflows := make([]string, 0)
	for _, p := range allPaths {
		if strings.HasPrefix(p, ".github/workflows/") && (strings.HasSuffix(p, ".yml") || strings.HasSuffix(p, ".yaml")) {
			workflows = append(workflows, p)
		}
	}
	uses := make([]actionUse, 0)
	for _, wf := range workflows {
		workflowUses, err := versionsWorkflowUses(filepath.Join(c.root, wf))
		if err != nil {
			c.rulef("versions-action", "%s: parse workflow %s: %v", rel, wf, err)
			continue
		}
		for _, use := range workflowUses {
			if use == "" || strings.HasPrefix(use, "./") {
				continue
			}
			if strings.HasPrefix(use, "docker://") {
				c.rulef("versions-action", "%s: docker:// action %s in %s is not supported; use a pinned image in platform.versions.images", rel, use, wf)
				continue
			}
			at := strings.LastIndex(use, "@")
			if at <= 0 {
				c.rulef("versions-action", "%s: uses %q in %s has no explicit @version", rel, use, wf)
				continue
			}
			uses = append(uses, actionUse{ID: use[:at], Version: use[at+1:], File: wf})
		}
	}
	entries := map[string]actionEntry{}
	for _, raw := range asList(doc["actions"]) {
		item, _ := asMap(raw)
		entry := actionEntry{
			ID:        stringValue(item["id"]),
			Version:   stringValue(item["version"]),
			Manifests: archStringList(item["manifests"]),
		}
		if entry.ID == "" || entry.Version == "" {
			continue
		}
		if _, dup := entries[entry.ID]; dup {
			c.rulef("versions-action", "%s: duplicate action %s", rel, entry.ID)
			continue
		}
		entries[entry.ID] = entry
		ref := entry.ID + "@" + entry.Version
		if len(entry.Manifests) == 0 {
			c.rulef("versions-action", "%s: action %s has no manifests", rel, entry.ID)
		}
		for _, manifest := range entry.Manifests {
			if !strings.HasPrefix(manifest, ".github/workflows/") {
				c.rulef("versions-action", "%s: action %s manifest %s must be a .github/workflows file", rel, entry.ID, manifest)
				continue
			}
			text := readTextFile(filepath.Join(c.root, manifest))
			if text == "" {
				c.rulef("versions-action", "%s: action %s manifest %s is not readable", rel, entry.ID, manifest)
				continue
			}
			if !strings.Contains(text, ref) {
				c.rulef("versions-action", "%s: %s does not reference %s", rel, manifest, ref)
			}
		}
	}
	used := map[string]bool{}
	for _, use := range uses {
		entry, ok := entries[use.ID]
		if !ok {
			c.rulef("versions-action", "%s: workflow %s uses %s@%s but platform.versions.actions has no matching row", rel, use.File, use.ID, use.Version)
			continue
		}
		if entry.Version != use.Version {
			c.rulef("versions-action", "%s: %s@%s in %s, matrix says %s", rel, use.ID, use.Version, use.File, entry.Version)
			continue
		}
		used[use.ID] = true
	}
	ids := make([]string, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !used[id] {
			c.rulef("versions-action", "%s: registered action %s@%s is not used by any workflow", rel, id, entries[id].Version)
		}
	}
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

// VersionToolMinimum 是宿主工具最低版本（供 versions_report -check-tools 使用）。
type VersionToolMinimum struct {
	ID         string
	MinVersion string
}

// LoadVersionToolMinimums 读取 platform.versions.tools 的最低版本声明。
func LoadVersionToolMinimums(root string) ([]VersionToolMinimum, error) {
	versionsPath := filepath.Join(root, "contracts/platform/versions.yaml")
	doc, err := loadYAML(versionsPath)
	if err != nil {
		return nil, err
	}
	out := make([]VersionToolMinimum, 0)
	for _, raw := range asList(doc["tools"]) {
		item, _ := asMap(raw)
		id := stringValue(item["id"])
		minVersion := stringValue(item["min_version"])
		if id == "" || minVersion == "" {
			continue
		}
		out = append(out, VersionToolMinimum{ID: id, MinVersion: minVersion})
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
		tools = append(tools, fmt.Sprintf("%s >=%s", stringValue(item["id"]), stringValue(item["min_version"])))
	}
	images := make([]string, 0)
	for _, raw := range asList(doc["images"]) {
		item, _ := asMap(raw)
		images = append(images, fmt.Sprintf("%s:%s", stringValue(item["id"]), stringValue(item["version"])))
	}
	services := make([]string, 0)
	for _, raw := range asList(doc["services"]) {
		item, _ := asMap(raw)
		services = append(services, fmt.Sprintf("%s %s (%s)", stringValue(item["id"]), stringValue(item["version"]), stringValue(item["kind"])))
	}
	actions := make([]string, 0)
	for _, raw := range asList(doc["actions"]) {
		item, _ := asMap(raw)
		actions = append(actions, fmt.Sprintf("%s@%s", stringValue(item["id"]), stringValue(item["version"])))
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
	b.WriteString("CI 动作: " + strings.Join(actions, " · ") + "\n")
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
