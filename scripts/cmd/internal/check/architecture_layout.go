// architecture_layout.go 校验 platform.architecture.layout：
// 根目录白名单、固定路径、目录增长策略（open/closed）、模块目录与派生/关联关系。
package check

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// archMatch 用仓库相对路径的 glob 匹配：逐段支持 * ? []，** 匹配零个或多个整段。
// 不使用 filepath.Match 是因为它不支持 **，也不能正确处理路径分隔差异。
func archMatch(pattern, name string) bool {
	pattern = strings.TrimPrefix(filepath.ToSlash(pattern), "./")
	name = strings.TrimPrefix(filepath.ToSlash(name), "./")
	if pattern == "" || name == "" {
		return pattern == name
	}
	ps := strings.Split(pattern, "/")
	ns := strings.Split(name, "/")
	type key struct{ i, j int }
	memo := map[key]bool{}
	var walk func(i, j int) bool
	walk = func(i, j int) bool {
		if i == len(ps) {
			return j == len(ns)
		}
		k := key{i, j}
		if v, ok := memo[k]; ok {
			return v
		}
		ok := false
		if ps[i] == "**" {
			// 零段：跳过 **；多段：吃掉当前路径段。
			ok = walk(i+1, j) || (j < len(ns) && walk(i, j+1))
		} else if j < len(ns) {
			if matched, err := path.Match(ps[i], ns[j]); err == nil && matched {
				ok = walk(i+1, j+1)
			}
		}
		memo[k] = ok
		return ok
	}
	return walk(0, 0)
}

func archMatchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if archMatch(p, name) {
			return true
		}
	}
	return false
}

func archIgnored(name string, ignores []string) bool {
	return archMatchAny(ignores, name)
}

func archStringList(v any) []string {
	out := make([]string, 0)
	for _, raw := range asList(v) {
		if s, ok := raw.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// archWalk 返回仓库相对路径（文件与目录，目录不带尾斜杠），跳过 ignore 命中的目录与文件。
func archWalk(root string, ignores []string) ([]string, error) {
	out := make([]string, 0)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, e := filepath.Rel(root, p)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if archIgnored(rel, ignores) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		out = append(out, rel)
		return nil
	})
	sort.Strings(out)
	return out, err
}

// validRepoPath 拒绝绝对路径与向上逃逸。
func validRepoPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(p), "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// validRepoGlob 在 validRepoPath 的基础上允许 * ? [] 与 ** 段。
func validRepoGlob(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(p), "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
		if part == "**" {
			continue
		}
		if _, err := path.Match(part, ""); err != nil {
			return false
		}
	}
	return true
}

// validNameGlob 校验只匹配单个目录项名的 glob（不能含路径分隔符）。
func validNameGlob(p string) bool {
	if p == "" || strings.Contains(p, "/") {
		return false
	}
	_, err := path.Match(p, "")
	return err == nil
}

func makefileHasTarget(root, target string) bool {
	b, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		return false
	}
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(target) + `\s*:`)
	return re.Match(b)
}

// makefileGenTargets 收集 `gen:` recipe 通过 $(MAKE) 直接调用的目标。
// derives 命令必须是 make gen 的一部分，避免生成物只能手工刷新而漂移。
func makefileGenTargets(root string) map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		return out
	}
	callRe := regexp.MustCompile(`\$\(MAKE\)\s+([A-Za-z0-9_.-]+)`)
	inGen := false
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "gen:") {
			inGen = true
			continue
		}
		if !inGen {
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, "\t") {
			break
		}
		for _, m := range callRe.FindAllStringSubmatch(line, -1) {
			out[m[1]] = true
		}
	}
	return out
}

// checkLayout 校验 platform.architecture.layout。
func (c *Checker) checkLayout() {
	if c.skipCodeLayout {
		return
	}
	layoutPath := filepath.Join(c.root, "contracts/platform/architecture/layout.yaml")
	doc, err := loadYAML(layoutPath)
	if err != nil {
		return
	}
	rel := relPath(c.root, layoutPath)
	ignores := archStringList(doc["ignore"])
	for _, pattern := range ignores {
		if !validRepoGlob(pattern) {
			c.rulef("layout-zone", "%s: ignore pattern %q is not a valid repo-relative glob", rel, pattern)
		}
	}

	// 1. 根目录白名单：除 entries 精确命中与 local glob 命中之外一律拒绝。
	rootDoc := asMapValue(doc["root"])
	entries := archStringList(rootDoc["entries"])
	entrySet := map[string]bool{}
	for _, e := range entries {
		entrySet[e] = true
	}
	locals := archStringList(rootDoc["local"])
	for _, pattern := range locals {
		if !validNameGlob(pattern) {
			c.rulef("layout-root", "%s: root.local pattern %q is not a valid entry-name glob", rel, pattern)
		}
	}
	actual, err := os.ReadDir(c.root)
	if err != nil {
		c.rulef("layout-root", "%s: read root: %v", rel, err)
	} else {
		for _, item := range actual {
			name := item.Name()
			if entrySet[name] {
				continue
			}
			allowedLocal := false
			for _, pattern := range locals {
				if !validNameGlob(pattern) {
					continue
				}
				if ok, _ := path.Match(pattern, name); ok {
					allowedLocal = true
					break
				}
			}
			if allowedLocal {
				continue
			}
			c.rulef("layout-root", "%s: root entry %q is not allowed; add it to root.entries or remove it", rel, name)
		}
	}
	for _, name := range entries {
		if _, err := os.Stat(filepath.Join(c.root, name)); err != nil {
			c.rulef("layout-root", "%s: root.entries %q does not exist", rel, name)
		}
	}

	// 2. 固定路径。
	for i, raw := range asList(doc["fixed"]) {
		item, _ := asMap(raw)
		p := stringValue(item["path"])
		kind := stringValue(item["kind"])
		if !validRepoPath(p) {
			c.rulef("layout-fixed", "%s: fixed[%d].path %q must be a repo-relative path", rel, i, p)
			continue
		}
		if archIgnored(p, ignores) {
			c.rulef("layout-fixed", "%s: fixed[%d] %s must not be ignored by ignore patterns", rel, i, p)
			continue
		}
		info, err := os.Stat(filepath.Join(c.root, p))
		if err != nil {
			c.rulef("layout-fixed", "%s: fixed path %s does not exist", rel, p)
			continue
		}
		switch kind {
		case "dir":
			if !info.IsDir() {
				c.rulef("layout-fixed", "%s: fixed path %s must be a directory", rel, p)
			}
		case "file":
			if info.IsDir() {
				c.rulef("layout-fixed", "%s: fixed path %s must be a file", rel, p)
			}
		}
	}

	allPaths, walkErr := archWalk(c.root, ignores)
	if walkErr != nil {
		c.rulef("layout-zone", "%s: walk repository: %v", rel, walkErr)
	}
	dirs := map[string]bool{}
	for _, p := range allPaths {
		if info, err := os.Stat(filepath.Join(c.root, p)); err == nil && info.IsDir() {
			dirs[p] = true
		}
	}

	// 3. zones。
	for i, raw := range asList(doc["zones"]) {
		zone, _ := asMap(raw)
		zonePath := stringValue(zone["path"])
		policy := stringValue(zone["policy"])
		if !validRepoGlob(zonePath) {
			c.rulef("layout-zone", "%s: zones[%d].path %q must be a repo-relative glob", rel, i, zonePath)
			continue
		}
		var zoneDirs []string
		if strings.ContainsAny(zonePath, "*?[") {
			for _, d := range allPaths {
				if dirs[d] && archMatch(zonePath, d) {
					zoneDirs = append(zoneDirs, d)
				}
			}
			if len(zoneDirs) == 0 {
				c.rulef("layout-zone", "%s: zones[%d].path %s matches no directory", rel, i, zonePath)
				continue
			}
		} else {
			info, err := os.Stat(filepath.Join(c.root, zonePath))
			if err != nil || !info.IsDir() {
				c.rulef("layout-zone", "%s: zones[%d].path %s is not a directory", rel, i, zonePath)
				continue
			}
			zoneDirs = []string{zonePath}
		}
		recursive, _ := zone["recursive"].(bool)
		switch policy {
		case "closed":
			allow := archStringList(zone["allow"])
			for _, pattern := range allow {
				if !validNameGlob(pattern) {
					c.rulef("layout-zone", "%s: zones[%d].allow pattern %q is not a valid entry-name glob", rel, i, pattern)
				}
			}
			for _, dir := range zoneDirs {
				children, err := os.ReadDir(filepath.Join(c.root, dir))
				if err != nil {
					continue
				}
				for _, child := range children {
					childRel := dir + "/" + child.Name()
					if archIgnored(childRel, ignores) {
						continue
					}
					if !archMatchAny(allow, child.Name()) {
						c.rulef("layout-zone", "%s: %s has undeclared entry %q in closed zone", rel, dir, child.Name())
					}
				}
			}
		case "open":
			files := archStringList(zone["files"])
			zoneDirsAllow := archStringList(zone["dirs"])
			for _, pattern := range append(append([]string{}, files...), zoneDirsAllow...) {
				if !validRepoGlob(pattern) {
					c.rulef("layout-zone", "%s: zones[%d] pattern %q is not a valid repo-relative glob", rel, i, pattern)
				}
			}
			for _, dir := range zoneDirs {
				prefix := dir + "/"
				for _, p := range allPaths {
					var sub string
					if recursive {
						if !strings.HasPrefix(p, prefix) {
							continue
						}
						sub = strings.TrimPrefix(p, prefix)
					} else {
						if !strings.HasPrefix(p, prefix) {
							continue
						}
						sub = strings.TrimPrefix(p, prefix)
						if strings.Contains(sub, "/") {
							continue
						}
					}
					if dirs[p] {
						if !archMatchAny(zoneDirsAllow, sub) {
							c.rulef("layout-zone", "%s: directory %s is not allowed in open zone %s", rel, p, dir)
						}
					} else if !archMatchAny(files, sub) {
						c.rulef("layout-zone", "%s: file %s is not allowed in open zone %s", rel, p, dir)
					}
				}
			}
		default:
			c.rulef("layout-zone", "%s: zones[%d] has unknown policy %q", rel, i, policy)
		}
	}

	// 4. 模块根的一级目录必须登记在 platform.registry.modules。
	modulesRoot := stringValue(asMapValue(doc["modules"])["root"])
	if !validRepoPath(modulesRoot) {
		c.rulef("layout-zone", "%s: modules.root %q must be a repo-relative path", rel, modulesRoot)
	} else if info, err := os.Stat(filepath.Join(c.root, modulesRoot)); err != nil || !info.IsDir() {
		c.rulef("layout-zone", "%s: modules.root %s is not a directory", rel, modulesRoot)
	} else {
		registered := map[string]bool{}
		if registry, err := loadYAML(filepath.Join(c.root, "contracts/platform/registry.yaml")); err == nil {
			for name := range asMapValue(registry["modules"]) {
				registered[name] = true
			}
		}
		children, _ := os.ReadDir(filepath.Join(c.root, modulesRoot))
		for _, child := range children {
			childRel := modulesRoot + "/" + child.Name()
			if archIgnored(childRel, ignores) {
				continue
			}
			if !child.IsDir() {
				c.rulef("layout-zone", "%s: unexpected file in modules root %s", rel, childRel)
				continue
			}
			if !registered[child.Name()] {
				c.rulef("layout-zone", "%s: unregistered module dir %s/%s", rel, modulesRoot, child.Name())
			}
		}
	}

	// 5. 派生与关联关系。
	genTargets := makefileGenTargets(c.root)
	for i, raw := range asList(doc["relations"]) {
		relation, _ := asMap(raw)
		kind := stringValue(relation["kind"])
		from := archStringList(relation["from"])
		to := archStringList(relation["to"])
		checkPattern := func(pattern string, allowIgnored bool) {
			if !validRepoGlob(pattern) {
				c.rulef("layout-relation", "%s: relations[%d] pattern %q must be a repo-relative glob", rel, i, pattern)
				return
			}
			matched := false
			for _, p := range allPaths {
				if archMatch(pattern, p) {
					matched = true
					break
				}
			}
			if !matched && !(allowIgnored && archIgnored(pattern, ignores)) {
				c.rulef("layout-relation", "%s: relations[%d] pattern %s matches no existing path", rel, i, pattern)
			}
		}
		for _, pattern := range from {
			checkPattern(pattern, false)
		}
		for _, pattern := range to {
			// to 命中 ignore 的路径（如 build/ 下的生成投影）可以在干净 checkout 中尚未生成。
			checkPattern(pattern, true)
		}
		if kind == "derives" {
			command := stringValue(relation["command"])
			for _, pattern := range from {
				if !strings.HasPrefix(pattern, "contracts/") {
					c.rulef("layout-relation", "%s: relations[%d] derives.from %s must be a contracts/ source pattern", rel, i, pattern)
				}
			}
			for _, pattern := range to {
				if strings.HasPrefix(pattern, "contracts/") {
					c.rulef("layout-relation", "%s: relations[%d] derives.to %s must not be inside contracts/ (projections live outside contracts)", rel, i, pattern)
				}
			}
			if command == "" {
				c.rulef("layout-relation", "%s: relations[%d] derives requires command \"make <target>\"", rel, i)
				continue
			}
			fields := strings.Fields(command)
			if len(fields) != 2 || fields[0] != "make" {
				c.rulef("layout-relation", "%s: relations[%d] command %q must be \"make <target>\"", rel, i, command)
				continue
			}
			if !makefileHasTarget(c.root, fields[1]) {
				c.rulef("layout-relation", "%s: relations[%d] command target %s is not in Makefile", rel, i, fields[1])
				continue
			}
			if !genTargets[fields[1]] {
				c.rulef("layout-relation", "%s: relations[%d] command target %s is not wired into make gen", rel, i, fields[1])
			}
		}
	}
}
