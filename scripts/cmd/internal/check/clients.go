// clients.go 校验 platform.registry.clients 注册表及其与 routes/pages 的绑定。
package check

import (
	"path/filepath"
	"strings"
)

const clientRefPrefix = "platform.registry.clients."

// clientName 拆 platform.registry.clients.<name>；只接受全路径 ID。
func clientName(ref string) (string, bool) {
	name, ok := strings.CutPrefix(ref, clientRefPrefix)
	if !ok || name == "" || strings.Contains(name, ".") {
		return "", false
	}
	return name, true
}

// clientRef 生成 client 全路径 ID。
func clientRef(name string) string { return clientRefPrefix + name }

// registryName 读取 registry 矩阵中的 name；registry 内部不再使用全路径。
func registryName(ref string) (string, bool) {
	if ref == "" || strings.Contains(ref, ".") {
		return "", false
	}
	return ref, true
}

// registryStatusActive 判断 client 是否进入引用校验阶段（开发完及之后）。
func registryStatusActive(status string) bool {
	switch status {
	case "developed", "testing", "tested", "preview", "released":
		return true
	}
	return false
}

// registryStatusHasCode 判断 module 是否要求代码目录存在（开发中及之后）。
func registryStatusHasCode(status string) bool {
	return status == "developing" || registryStatusActive(status)
}

// clientInfo 是 platform.registry.clients 中的一个终端。
type clientInfo struct {
	Name    string
	Modules []string
	Status  string
}

// loadClients 读取 platform.registry.clients 的 clients；缺失时返回空表，由 schema.load 报错。
func (c *Checker) loadClients() map[string]clientInfo {
	if c.clients != nil {
		return c.clients
	}
	c.clients = map[string]clientInfo{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/registry.yaml"))
	if err != nil {
		return c.clients
	}
	for name, raw := range asMapValue(doc["clients"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		status := stringValue(item["status"])
		if status == "" {
			status = "planning"
		}
		c.clients[name] = clientInfo{
			Name:    name,
			Modules: stringList(item["modules"]),
			Status:  status,
		}
	}
	return c.clients
}

// activeClients 返回进入引用校验阶段的 client（开发完及之后）。
func (c *Checker) activeClients() map[string]bool {
	out := map[string]bool{}
	for name, client := range c.loadClients() {
		if registryStatusActive(client.Status) {
			out[name] = true
		}
	}
	return out
}

// checkClientModules 校验 client ↔ module 双向引用一致。
func (c *Checker) checkClientModules() {
	clientsRel := "contracts/platform/registry.yaml"
	modulesRel := "contracts/platform/registry.yaml"
	doc, err := loadYAML(filepath.Join(c.root, modulesRel))
	if err != nil {
		return
	}
	moduleClients := map[string]map[string]bool{}
	for name, raw := range asMapValue(doc["modules"]) {
		item, _ := asMap(raw)
		set := map[string]bool{}
		for _, ref := range stringList(item["clients"]) {
			client, ok := registryName(ref)
			if !ok {
				c.rulef("client-module-binding", "%s: module %s client %s must be a client name", modulesRel, name, ref)
				continue
			}
			set[client] = true
		}
		moduleClients[name] = set
	}
	clients := c.loadClients()
	for _, clientName := range sortedKeysOf(clients) {
		client := clients[clientName]
		for _, ref := range client.Modules {
			module, ok := registryName(ref)
			if !ok {
				c.rulef("client-module-binding", "%s: client %s module %s must be a module name", clientsRel, clientName, ref)
				continue
			}
			target, ok := moduleClients[module]
			if !ok {
				c.rulef("client-module-binding", "%s: client %s references unknown module %s", clientsRel, clientName, ref)
				continue
			}
			if !target[clientName] {
				c.rulef("client-module-binding", "%s: module %s must list client %s in clients", modulesRel, module, clientName)
			}
		}
	}
	for _, module := range sortedKeysOf(moduleClients) {
		for _, client := range sortedSetKeys(moduleClients[module]) {
			info, ok := clients[client]
			if !ok {
				c.rulef("client-module-binding", "%s: module %s references unknown client %s", modulesRel, module, client)
				continue
			}
			if !containsString(info.Modules, module) {
				c.rulef("client-module-binding", "%s: client %s must list module %s in modules", clientsRel, client, module)
			}
		}
	}
}

// checkClientBindings 校验 routes / pages 的 client 双向绑定。
func (c *Checker) checkClientBindings() {
	active := c.activeClients()
	routes, _, err := c.featureRoutesDoc()
	if err != nil {
		return
	}
	routesRel := "contracts/features/routes.yaml"
	routesClients := map[string]bool{}
	for key := range rootMapEntries(routes, mustFields(c, "feature.routes")) {
		routesClients[key] = true
		if !active[key] {
			c.rulef("client-binding", "%s: routes client %s must be an active platform client", routesRel, key)
		}
	}
	pageClients := map[string]bool{}
	for pageID, page := range c.pages {
		for _, ref := range page.Clients {
			client, ok := clientName(ref)
			if !ok {
				c.rulef("client-binding", "%s: info.clients %s must be a full platform.registry.clients.<name> ID", pageID, ref)
				continue
			}
			pageClients[client] = true
			if !active[client] {
				c.rulef("client-binding", "%s: info.clients %s is not an active platform client", pageID, ref)
			}
		}
	}
	for _, client := range sortedKeys(routesClients) {
		if !pageClients[client] {
			c.rulef("client-binding", "%s: routes client %s is not used by any page info.clients", routesRel, client)
		}
	}
	for _, client := range sortedKeys(pageClients) {
		if !routesClients[client] {
			c.rulef("client-binding", "contracts/features/routes.yaml: client %s has pages but no routes group", client)
		}
	}
}

// mustFields 返回类型模板字段；加载失败时返回空树。
func mustFields(c *Checker, typ string) []Field {
	schema, err := c.loadSchemaByType(typ)
	if err != nil {
		return nil
	}
	return schema.Fields
}
