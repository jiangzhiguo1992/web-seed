// clients.go 校验 platform.clients 注册表及其与 project/routes/pages/protocols 的双向绑定。
package check

import (
	"path/filepath"
	"sort"
)

// clientInfo 是 platform.clients 中的一个 client。
type clientInfo struct {
	Name string
	Kind string
	App  string
	APIs []string
}

// loadClients 读取 platform.clients；缺失时返回空表，由 schema.load 报错。
func (c *Checker) loadClients() map[string]clientInfo {
	if c.clients != nil {
		return c.clients
	}
	c.clients = map[string]clientInfo{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/clients.yaml"))
	if err != nil {
		return c.clients
	}
	for name, raw := range asMapValue(doc["clients"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		c.clients[name] = clientInfo{
			Name: name,
			Kind: stringValue(item["kind"]),
			App:  stringValue(item["app"]),
			APIs: stringList(item["apis"]),
		}
	}
	return c.clients
}

// hasClient 判断 client 是否存在。
func (c *Checker) hasClient(name string) bool {
	_, ok := c.loadClients()[name]
	return ok
}

// apiClients 返回全部 kind=api 的 client。
func (c *Checker) apiClients() map[string]bool {
	out := map[string]bool{}
	for name, client := range c.loadClients() {
		if client.Kind == "api" {
			out[name] = true
		}
	}
	return out
}

// webRouteClients 返回 registry 中 kind=web、对应 project app 声明 routes=feature.routes 的 client。
func (c *Checker) webRouteClients() map[string]bool {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/project.yaml"))
	if err != nil {
		return nil
	}
	apps, _ := asMap(doc["apps"])
	out := map[string]bool{}
	for name, client := range c.loadClients() {
		if client.Kind != "web" {
			continue
		}
		app, _ := asMap(apps[client.App])
		if app == nil {
			continue
		}
		if kind, _ := app["kind"].(string); kind != "web" {
			continue
		}
		if routes, _ := app["routes"].(string); routes == "feature.routes" {
			out[name] = true
		}
	}
	return out
}

// checkClientRegistry 校验 client 注册表与 project.yaml 应用拓扑一一对应。
func (c *Checker) checkClientRegistry() {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/project.yaml"))
	if err != nil {
		c.rulef("schema.load", "contracts/project.yaml: %v", err)
		return
	}
	apps, _ := asMap(doc["apps"])
	clients := c.loadClients()
	rel := "contracts/platform/clients.yaml"
	apiByApp := map[string]string{}
	webByApp := map[string]string{}
	for _, name := range sortedKeysOf(clients) {
		client := clients[name]
		app, _ := asMap(apps[client.App])
		if app == nil {
			c.rulef("client-registry", "%s: client %s references unknown project app %s", rel, name, client.App)
			continue
		}
		kind, _ := app["kind"].(string)
		switch client.Kind {
		case "api":
			if kind != "api" {
				c.rulef("client-registry", "%s: api client %s must map to a kind=api app, got %s", rel, name, kind)
			}
			if appClient, _ := app["client"].(string); appClient != name {
				c.rulef("client-registry", "%s: api client %s must equal project app %s client %q", rel, name, client.App, appClient)
			}
			if prev := apiByApp[client.App]; prev != "" {
				c.rulef("client-registry", "%s: api clients %s and %s both map to app %s", rel, prev, name, client.App)
			}
			apiByApp[client.App] = name
			if len(client.APIs) > 0 {
				c.rulef("client-registry", "%s: api client %s must not declare apis", rel, name)
			}
		case "web":
			if kind != "web" {
				c.rulef("client-registry", "%s: web client %s must map to a kind=web app, got %s", rel, name, kind)
			}
			if routes, _ := app["routes"].(string); routes != "feature.routes" {
				c.rulef("client-registry", "%s: web client %s app %s must declare routes=feature.routes", rel, name, client.App)
			}
			if len(client.APIs) == 0 {
				c.rulef("client-registry", "%s: web client %s requires non-empty apis", rel, name)
			}
			for _, api := range client.APIs {
				target, ok := clients[api]
				if !ok || target.Kind != "api" {
					c.rulef("client-registry", "%s: web client %s api %s is not a declared api client", rel, name, api)
				}
			}
			if prev := webByApp[client.App]; prev != "" {
				c.rulef("client-registry", "%s: web clients %s and %s both map to app %s", rel, prev, name, client.App)
			}
			webByApp[client.App] = name
		default:
			c.rulef("client-registry", "%s: client %s kind must be api or web", rel, name)
		}
	}
	for name, raw := range apps {
		app, _ := asMap(raw)
		kind, _ := app["kind"].(string)
		switch kind {
		case "api":
			if client, _ := app["client"].(string); client != "" && apiByApp[name] == "" {
				c.rulef("client-registry", "contracts/project.yaml: api app %s client %s is not declared in platform.clients", name, client)
			}
		case "web":
			if webByApp[name] == "" {
				c.rulef("client-registry", "contracts/project.yaml: web app %s is not declared in platform.clients", name)
			}
		}
	}
}

// checkClientBindings 校验 routes / pages / protocol / flow 的 client 双向绑定。
func (c *Checker) checkClientBindings() {
	clients := c.loadClients()
	web := c.webRouteClients()
	routes, _, err := c.featureRoutesDoc()
	if err != nil {
		return
	}
	routesRel := "contracts/features/routes.yaml"
	routesClients := map[string]bool{}
	for key := range rootMapEntries(routes, mustFields(c, "feature.routes")) {
		routesClients[key] = true
		if !web[key] {
			c.rulef("client-binding", "%s: routes client %s must be a platform.clients web client with routes=feature.routes", routesRel, key)
		}
	}
	pageClients := map[string]bool{}
	for pageID, page := range c.pages {
		for _, client := range page.Clients {
			pageClients[client] = true
			info, ok := clients[client]
			if !ok || info.Kind != "web" {
				c.rulef("client-binding", "%s: info.clients %s is not a declared web client", pageID, client)
				continue
			}
			if !web[client] {
				c.rulef("client-binding", "%s: info.clients %s app must declare routes=feature.routes", pageID, client)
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
			c.rulef("client-binding", "contracts/project.yaml: web client %s has pages but no routes group", client)
		}
	}

	// flow operation step 调用的 protocol 必须对调用页面的每个 web client 可达。
	for flowID, ops := range c.flowOperationProtocols {
		for opID, protocols := range ops {
			for protocol := range protocols {
				info, ok := c.httpOps[protocol]
				if !ok {
					continue
				}
				for _, target := range c.operationPageClients(flowID + ".operations." + opID) {
					pageID, pageClient := target[0], target[1]
					client := clients[pageClient]
					if client.Kind != "web" {
						continue
					}
					if !intersects(client.APIs, info.MountClients) {
						c.rulef("client-binding", "%s: page %s client %s (apis %v) cannot call protocol %s (clients %v)", pageID, pageID, pageClient, client.APIs, protocol, sortedSetKeys(info.MountClients))
					}
				}
			}
		}
	}
}

// operationPageClients 返回引用 operation 的页面及其 client 列表。
func (c *Checker) operationPageClients(operation string) [][2]string {
	var out [][2]string
	for pageID, page := range c.pages {
		for _, action := range page.Actions {
			for _, step := range action.Steps {
				if step.Kind == "operations" && step.Operation == operation {
					for _, client := range page.Clients {
						out = append(out, [2]string{pageID, client})
					}
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i][0] != out[j][0] {
			return out[i][0] < out[j][0]
		}
		return out[i][1] < out[j][1]
	})
	return out
}

func intersects(a []string, b map[string]bool) bool {
	for _, item := range a {
		if b[item] {
			return true
		}
	}
	return false
}

// mustFields 返回类型模板字段；加载失败时返回空树。
func mustFields(c *Checker, typ string) []Field {
	schema, err := c.loadSchemaByType(typ)
	if err != nil {
		return nil
	}
	return schema.Fields
}
