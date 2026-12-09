// modules.go 校验模块注册表，并拒绝未登记的 owner_module。
package check

import (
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
	for _, raw := range asList(doc["modules"]) {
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
