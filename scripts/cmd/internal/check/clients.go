// clients.go 校验 plug.registry.clients 注册表及其与 routes/pages 的绑定。
package check

import (
	"path/filepath"
	"strings"
)

const clientRefPrefix = "plug.registry.clients."
const viewClientKeyPrefix = "client_"

// clientName 拆 plug.registry.clients.<name>；只接受全路径 ID。
func clientName(ref string) (string, bool) {
	name, ok := strings.CutPrefix(ref, clientRefPrefix)
	if !ok || name == "" || strings.Contains(name, ".") {
		return "", false
	}
	return name, true
}

// clientRef 生成 client 全路径 ID。
func clientRef(name string) string { return clientRefPrefix + name }

// viewClientKey 是 view.routes / view.topics 顶层对 client 的命名空间隔离标识。
func viewClientKey(name string) string { return viewClientKeyPrefix + name }

// viewClientName 去掉 view 顶层 client key 的固定前缀，得到 plug.registry.clients 的短名。
func viewClientName(key string) (string, bool) {
	name, ok := strings.CutPrefix(key, viewClientKeyPrefix)
	if !ok || name == "" || strings.Contains(name, ".") {
		return "", false
	}
	return name, true
}

// registryName 读取 registry 矩阵中的 name；registry 内部不再使用全路径。
func registryName(ref string) (string, bool) {
	if ref == "" || strings.Contains(ref, ".") {
		return "", false
	}
	return ref, true
}

// clientInfo 是 plug.registry.clients 中的一个终端。
type clientInfo struct {
	Name    string
	Modules []string
}

// loadClients 读取 plug.registry.clients 的 clients；缺失时返回空表，由 schema.load 报错。
func (c *Checker) loadClients() map[string]clientInfo {
	if c.clients != nil {
		return c.clients
	}
	c.clients = map[string]clientInfo{}
	doc, err := c.loadYAML(filepath.Join(c.root, "contracts/plug/registry.yaml"))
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
	clientsRel := "contracts/plug/registry.yaml"
	modulesRel := "contracts/plug/registry.yaml"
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
	routes, _, err := c.viewRoutesDoc()
	if err != nil {
		return
	}
	routesRel := "contracts/view/routes.yaml"
	routesClients := map[string]bool{}
	for key := range routes {
		if key == "id" || key == "summary" || key == "schema_version" || key == "stability" || key == "do_not" || key == "not_found" || key == "redirects" || key == "codes" {
			continue
		}
		client, ok := viewClientName(key)
		if !ok {
			continue
		}
		if _, ok := asMap(routes[key]); ok {
			routesClients[client] = true
		}
		if !registered[client] {
			c.rulef("client-binding", "%s: routes client %s must be a registered plug client", routesRel, key)
		}
	}
	ownerClients := map[string]bool{}
	for id, fd := range c.loadViewDocs() {
		if fd.OwnerClient == "" {
			c.rulef("client-binding", "%s: owner_client is required", id)
			continue
		}
		client, ok := clientName(fd.OwnerClient)
		if !ok {
			c.rulef("client-binding", "%s: owner_client %s must be a full plug.registry.clients.<name> ID", id, fd.OwnerClient)
			continue
		}
		ownerClients[client] = true
		if !registered[client] {
			c.rulef("client-binding", "%s: owner_client %s is not a registered plug client", id, fd.OwnerClient)
		}
	}
	for _, client := range sortedKeys(routesClients) {
		if !ownerClients[client] {
			c.rulef("client-binding", "%s: routes client %s is not used by any view contract owner_client", routesRel, client)
		}
	}
	for _, client := range sortedKeys(ownerClients) {
		if !routesClients[client] {
			c.rulef("client-binding", "contracts/view/routes.yaml: client %s has view contracts but no routes group", client)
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
