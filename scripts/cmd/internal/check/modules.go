// modules.go 校验模块注册表，并拒绝未登记的 owner_module。
package check

import (
	"os"
	"path/filepath"
	"strings"
)

type moduleSet map[string]bool

// loadModuleNames 读取 platform.modules 的模块名集合。
func loadModuleNames(root string) (moduleSet, error) {
	path := filepath.Join(root, "contracts/platform/registry/modules.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	modules := moduleSet{}
	for _, raw := range asList(doc["items"]) {
		item, _ := asMap(raw)
		if name, _ := item["name"].(string); name != "" {
			modules[name] = true
		}
	}
	return modules, nil
}

// checkModules 加载 contracts/platform/registry/modules.yaml，并校验所有契约的 owner_module。
func (c *Checker) checkModules() moduleSet {
	modules, err := loadModuleNames(c.root)
	if err != nil {
		path := filepath.Join(c.root, "contracts/platform/registry/modules.yaml")
		c.rulef("schema.load", "%s: %v", relPath(c.root, path), err)
		return nil
	}
	c.checkModuleLayout()
	if len(modules) == 0 {
		return modules
	}
	for _, file := range walkYAML(c.root, "contracts") {
		frel := relPath(c.root, file)
		if strings.HasPrefix(frel, "contracts/_meta/") {
			continue
		}
		fdoc, err := loadYAML(file)
		if err != nil {
			continue
		}
		module, _ := fdoc["owner_module"].(string)
		if module != "" && !modules[module] {
			c.rulef("schema.ref", "%s: unknown owner_module %s (not in platform.modules)", frel, module)
		}
	}
	return modules
}

// moduleLayout 是 modules.yaml 中一个模块的目录/文件约束。
type moduleLayout struct {
	Name   string
	Status string
	Dirs   []string
	Files  []string
}

// checkModuleLayout 校验模块目录/文件约束：通用默认 + item 列表；active 条目必须真实存在。
// scan 是无条件的：模块业务代码目录下不允许出现未登记的子目录/文件。
func (c *Checker) checkModuleLayout() {
	path := filepath.Join(c.root, "contracts/platform/registry/modules.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	general, _ := asMap(doc["modules"])
	baseDirs := stringList(general["dirs"])
	baseFiles := stringList(general["files"])
	baseDirSet := map[string]bool{}
	allItemDirs := map[string]bool{}
	var items []moduleLayout
	hasActive := false
	for _, raw := range asList(doc["items"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		layout := moduleLayout{
			Name:   stringValue(item["name"]),
			Status: stringValue(item["status"]),
			Dirs:   stringList(item["dirs"]),
			Files:  stringList(item["files"]),
		}
		if layout.Status == "" {
			layout.Status = "active"
		}
		if layout.Status != "planned" {
			hasActive = true
		}
		for _, dir := range layout.Dirs {
			allItemDirs[dir] = true
		}
		items = append(items, layout)
	}

	for _, dir := range baseDirs {
		baseDirSet[dir] = true
		if !validRepoPath(dir) {
			c.rulef("module-registry", "%s: modules dir %q must be a repo-relative path", rel, dir)
			continue
		}
		if hasActive && !c.skipCodeLayout {
			info, err := os.Stat(filepath.Join(c.root, dir))
			if err != nil || !info.IsDir() {
				c.rulef("module-registry", "%s: modules dir %s does not exist", rel, dir)
			}
		}
	}
	baseFileSet := map[string]bool{}
	for _, file := range baseFiles {
		baseFileSet[file] = true
		if !validRepoPath(file) {
			c.rulef("module-registry", "%s: modules file %q must be a repo-relative path", rel, file)
			continue
		}
		if hasActive && !c.skipCodeLayout {
			info, err := os.Stat(filepath.Join(c.root, file))
			if err != nil || info.IsDir() {
				c.rulef("module-registry", "%s: modules file %s does not exist", rel, file)
			}
		}
	}

	if !c.skipCodeLayout {
		for _, root := range baseDirs {
			c.checkModuleRoot(rel, root, allItemDirs, baseFileSet)
		}
	}

	for _, item := range items {
		dirSet := map[string]bool{}
		fileSet := map[string]bool{}
		for _, dir := range item.Dirs {
			dirSet[dir] = true
			if !validRepoPath(dir) {
				c.rulef("module-registry", "%s: module %s dir %q must be a repo-relative path", rel, item.Name, dir)
				continue
			}
			if len(baseDirs) > 0 && !underAnyDir(dir, baseDirSet) {
				c.rulef("module-registry", "%s: module %s dir %s is not under modules.dirs", rel, item.Name, dir)
			}
			if item.Status != "planned" && !c.skipCodeLayout {
				info, err := os.Stat(filepath.Join(c.root, dir))
				if err != nil || !info.IsDir() {
					c.rulef("module-registry", "%s: module %s dir %s does not exist", rel, item.Name, dir)
				}
			}
		}
		for _, file := range item.Files {
			fileSet[file] = true
			if !validRepoPath(file) {
				c.rulef("module-registry", "%s: module %s file %q must be a repo-relative path", rel, item.Name, file)
				continue
			}
			if !underAnyDir(file, dirSet) {
				c.rulef("module-registry", "%s: module %s file %s is not under the module dir", rel, item.Name, file)
			}
			if item.Status != "planned" && !c.skipCodeLayout {
				info, err := os.Stat(filepath.Join(c.root, file))
				if err != nil || info.IsDir() {
					c.rulef("module-registry", "%s: module %s file %s does not exist", rel, item.Name, file)
				}
			}
		}
		if !c.skipCodeLayout {
			scanned := map[string]bool{}
			for _, dir := range item.Dirs {
				c.scanModuleDir(rel, item.Name, dir, dirSet, fileSet, scanned)
			}
		}
	}
}

// checkModuleRoot 校验 modules.dirs 根目录下没有未登记的模块目录/文件。
func (c *Checker) checkModuleRoot(rel, root string, itemDirs, baseFiles map[string]bool) {
	entries, err := os.ReadDir(filepath.Join(c.root, root))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if ignoredCodeEntry(entry.Name()) {
			continue
		}
		child := root + "/" + entry.Name()
		if entry.IsDir() {
			if !itemDirs[child] {
				c.rulef("module-registry", "%s: unregistered module dir %s", rel, child)
			}
			continue
		}
		if !baseFiles[child] {
			c.rulef("module-registry", "%s: unregistered module file %s", rel, child)
		}
	}
}

// scanModuleDir 递归校验模块目录：子目录/文件必须在 item 的 dirs/files 中登记。
func (c *Checker) scanModuleDir(rel, name, dir string, dirs, files, scanned map[string]bool) {
	if scanned[dir] {
		return
	}
	scanned[dir] = true
	entries, err := os.ReadDir(filepath.Join(c.root, dir))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if ignoredCodeEntry(entry.Name()) {
			continue
		}
		child := dir + "/" + entry.Name()
		if entry.IsDir() {
			if !dirs[child] {
				c.rulef("module-registry", "%s: module %s has unregistered dir %s", rel, name, child)
				continue
			}
			c.scanModuleDir(rel, name, child, dirs, files, scanned)
			continue
		}
		if !files[child] {
			c.rulef("module-registry", "%s: module %s has unregistered file %s", rel, name, child)
		}
	}
}

// underAnyDir 报告文件是否位于声明的某个目录之下。
func underAnyDir(file string, dirs map[string]bool) bool {
	file = filepath.ToSlash(file)
	for dir := range dirs {
		prefix := strings.TrimSuffix(filepath.ToSlash(dir), "/") + "/"
		if strings.HasPrefix(file, prefix) {
			return true
		}
	}
	return false
}
