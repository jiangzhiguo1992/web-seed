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

// clientInfo 是 platform.registry.clients 中的一个终端。
type clientInfo struct {
	Name    string
	Modules []string
}

// loadClients 读取 platform.registry.clients 的 clients；缺失时返回空表，由 schema.load 报错。
func (c *Checker) loadClients() map[string]clientInfo {
	if c.clients != nil {
		return c.clients
	}
	c.clients = map[string]clientInfo{}
	doc, err := c.loadYAML(filepath.Join(c.root, "contracts/platform/registry.yaml"))
	if err != nil {
		return c.clients
	}
	for name, raw := range asMapValue(doc["clients"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		c.clients[name] = clientInfo{
			Name:    name,
			Modules: stringList(item["modules"]),
		}
	}
	return c.clients
}

// clientSet 返回全部已登记 client。
func (c *Checker) clientSet() map[string]bool {
	out := map[string]bool{}
	for name := range c.loadClients() {
		out[name] = true
	}
	return out
}

// checkClientModules 校验 client ↔ module 双向引用一致。
func (c *Checker) checkClientModules() {
	clientsRel := "contracts/platform/registry.yaml"
	modulesRel := "contracts/platform/registry.yaml"
	doc, err := c.loadYAML(filepath.Join(c.root, modulesRel))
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

// checkClientBindings 校验 routes / 三类功能容器的 client 双向绑定。
func (c *Checker) checkClientBindings() {
	registered := c.clientSet()
	routes, _, err := c.featureRoutesDoc()
	if err != nil {
		return
	}
	routesRel := "contracts/features/routes.yaml"
	routesClients := map[string]bool{}
	for key := range routes {
		if key == "id" || key == "summary" || key == "schema_version" || key == "stability" || key == "do_not" || key == "not_found" || key == "redirects" || key == "codes" {
			continue
		}
		if _, ok := asMap(routes[key]); ok {
			routesClients[key] = true
		}
		if !registered[key] {
			c.rulef("client-binding", "%s: routes client %s must be a registered platform client", routesRel, key)
		}
	}
	ownerClients := map[string]bool{}
	for id, fd := range c.loadFeatureDocs() {
		if fd.OwnerClient == "" {
			continue
		}
		client, ok := clientName(fd.OwnerClient)
		if !ok {
			c.rulef("client-binding", "%s: owner_client %s must be a full platform.registry.clients.<name> ID", id, fd.OwnerClient)
			continue
		}
		ownerClients[client] = true
		if !registered[client] {
			c.rulef("client-binding", "%s: owner_client %s is not a registered platform client", id, fd.OwnerClient)
		}
	}
	for _, client := range sortedKeys(routesClients) {
		if !ownerClients[client] {
			c.rulef("client-binding", "%s: routes client %s is not used by any feature contract owner_client", routesRel, client)
		}
	}
	for _, client := range sortedKeys(ownerClients) {
		if !routesClients[client] {
			c.rulef("client-binding", "contracts/features/routes.yaml: client %s has feature contracts but no routes group", client)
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
