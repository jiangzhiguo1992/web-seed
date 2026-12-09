// placement.go 校验代码落点：应用目录存在性、目录级反向白名单与模块根目录。
package check

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// placementDir 是 placement.apps.*.dirs 中的一项。
type placementDir struct {
	Path string
	Scan bool
}

// checkPlacement 校验 platform.architecture.placement。
func (c *Checker) checkPlacement() {
	if c.skipCodeLayout {
		return
	}
	path := filepath.Join(c.root, "contracts/platform/architecture/placement.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	project, err := loadYAML(filepath.Join(c.root, "contracts/project.yaml"))
	if err != nil {
		return
	}
	projectApps, _ := asMap(project["apps"])
	placementApps, _ := asMap(doc["apps"])
	for name, raw := range placementApps {
		if _, ok := projectApps[name]; !ok {
			c.rulef("placement-registry", "%s: app %s is not declared in project.yaml", rel, name)
			continue
		}
		app, _ := asMap(raw)
		c.checkPlacementApp(rel, name, app)
	}
	for name := range projectApps {
		if _, ok := placementApps[name]; !ok {
			c.rulef("placement-registry", "%s: project app %s is missing from placement", rel, name)
		}
	}
	c.checkPlacementModules(rel, doc)
}

// checkPlacementApp 校验一个应用的目录存在性与反向目录白名单。
func (c *Checker) checkPlacementApp(rel, appName string, app map[string]any) {
	dirs := map[string]placementDir{}
	var ordered []string
	for _, raw := range asList(app["dirs"]) {
		item, _ := asMap(raw)
		path := stringValue(item["path"])
		if path == "" {
			continue
		}
		scan, _ := item["scan"].(bool)
		dirs[path] = placementDir{Path: path, Scan: scan}
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	for _, dir := range ordered {
		if !validRepoPath(dir) {
			c.rulef("placement-registry", "%s: app %s dir %q must be a repo-relative path", rel, appName, dir)
			continue
		}
		info, err := os.Stat(filepath.Join(c.root, dir))
		if err != nil || !info.IsDir() {
			c.rulef("placement-registry", "%s: app %s dir %s does not exist", rel, appName, dir)
		}
	}
	scanned := map[string]bool{}
	for _, dir := range ordered {
		if dirs[dir].Scan {
			c.scanPlacementDir(rel, appName, dir, dirs, scanned)
		}
	}
}

// scanPlacementDir 递归校验 scan=true 的目录：子目录必须已登记，文件不逐个登记。
func (c *Checker) scanPlacementDir(rel, appName, dir string, dirs map[string]placementDir, scanned map[string]bool) {
	if scanned[dir] {
		return
	}
	scanned[dir] = true
	entries, err := os.ReadDir(filepath.Join(c.root, dir))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || ignoredPlacementEntry(entry.Name()) {
			continue
		}
		child := dir + "/" + entry.Name()
		declared, ok := dirs[child]
		if !ok {
			c.rulef("placement-registry", "%s: app %s has unregistered dir %s", rel, appName, child)
			continue
		}
		if declared.Scan {
			c.scanPlacementDir(rel, appName, child, dirs, scanned)
		}
	}
}

// checkPlacementModules 校验模块根目录：一级目录必须是已登记模块，active 模块目录必须存在。
func (c *Checker) checkPlacementModules(rel string, doc map[string]any) {
	general, _ := asMap(doc["modules"])
	root := stringValue(general["root"])
	if root == "" {
		return
	}
	if !validRepoPath(root) {
		c.rulef("placement-registry", "%s: modules.root %q must be a repo-relative path", rel, root)
		return
	}
	modules, _ := loadYAML(filepath.Join(c.root, "contracts/platform/registry/modules.yaml"))
	statuses := map[string]string{}
	hasActive := false
	for _, raw := range asList(modules["items"]) {
		item, _ := asMap(raw)
		name := stringValue(item["name"])
		if name == "" {
			continue
		}
		status := stringValue(item["status"])
		if status == "" {
			status = "active"
		}
		statuses[name] = status
		if status != "planned" {
			hasActive = true
		}
	}
	info, err := os.Stat(filepath.Join(c.root, root))
	rootExists := err == nil && info.IsDir()
	if !rootExists {
		if hasActive {
			c.rulef("placement-registry", "%s: modules.root %s does not exist", rel, root)
		}
		return
	}
	entries, err := os.ReadDir(filepath.Join(c.root, root))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || ignoredPlacementEntry(entry.Name()) {
			continue
		}
		name := entry.Name()
		if _, ok := statuses[name]; !ok {
			c.rulef("placement-registry", "%s: unregistered module dir %s/%s", rel, root, name)
		}
	}
	for name, status := range statuses {
		if status == "planned" {
			continue
		}
		info, err := os.Stat(filepath.Join(c.root, root, name))
		if err != nil || !info.IsDir() {
			c.rulef("placement-registry", "%s: module %s dir %s/%s does not exist", rel, name, root, name)
		}
	}
}

// ignoredPlacementEntry 忽略占位与操作系统垃圾文件/目录。
func ignoredPlacementEntry(name string) bool {
	switch name {
	case ".gitkeep", ".DS_Store", "Thumbs.db":
		return true
	}
	return false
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
