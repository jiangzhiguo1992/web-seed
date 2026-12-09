// modules.go 校验模块注册表，并拒绝未登记的 owner_module / owner_client。
package check

import (
	"path/filepath"
	"strings"
)

type moduleSet map[string]bool

const moduleRefPrefix = "platform.registry.modules."

// moduleName 拆 platform.registry.modules.<name>；只接受全路径 ID。
func moduleName(ref string) (string, bool) {
	name, ok := strings.CutPrefix(ref, moduleRefPrefix)
	if !ok || name == "" || strings.Contains(name, ".") {
		return "", false
	}
	return name, true
}

// moduleRef 生成模块全路径 ID。
func moduleRef(name string) string { return moduleRefPrefix + name }

// loadModuleNames 读取 platform.registry.modules 的模块名集合。
func loadModuleNames(root string) (moduleSet, error) {
	path := filepath.Join(root, "contracts/platform/registry.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	modules := moduleSet{}
	for name := range asMapValue(doc["modules"]) {
		modules[name] = true
	}
	return modules, nil
}

// checkModules 加载 contracts/platform/registry.yaml，并校验所有契约的 owner_module / owner_client。
func (c *Checker) checkModules() moduleSet {
	modules, err := loadModuleNames(c.root)
	if err != nil {
		path := filepath.Join(c.root, "contracts/platform/registry.yaml")
		c.rulef("schema.load", "%s: %v", relPath(c.root, path), err)
		return nil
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
		if module != "" && len(modules) > 0 {
			name, ok := moduleName(module)
			if !ok || !modules[name] {
				c.rulef("schema.ref", "%s: unknown owner_module %s (not in platform.registry.modules)", frel, module)
			}
		}
		client, _ := fdoc["owner_client"].(string)
		if client == "" {
			continue
		}
		name, ok := clientName(client)
		if !ok || !c.clientSet()[name] {
			c.rulef("owner-client", "%s: unknown owner_client %s (not in platform.registry.clients)", frel, client)
			continue
		}
		if refs, ok := ownerClientRefs(fdoc); ok && !containsString(refs, client) {
			c.rulef("owner-client", "%s: owner_client %s must be listed in the file's client set", frel, client)
		}
	}
	return modules
}

// ownerClientRefs 返回功能/协议文件声明的 client 集合，用于 owner_client 自洽校验。
func ownerClientRefs(doc map[string]any) ([]string, bool) {
	if info, ok := asMap(doc["info"]); ok {
		if refs, ok := info["clients"]; ok {
			return stringList(refs), true
		}
	}
	if mount, ok := asMap(doc["mount"]); ok {
		if refs, ok := mount["clients"]; ok {
			return stringList(refs), true
		}
	}
	return nil, false
}
