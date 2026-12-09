// clients.go 校验 platform.clients 注册表及其与 project/routes/pages/protocols 的双向绑定。
package check

import (
	"path/filepath"
	"sort"
)

// clientInfo 是 platform.clients 中的一个终端。
type clientInfo struct {
	Name   string
	Apps   map[string]string
	APIs   []string
	Status string
}

// hasApp 报告终端是否声明了某类应用。
func (c clientInfo) hasApp(kind string) bool {
	return c.Apps[kind] != ""
}

// loadClients 读取 platform.clients 的 items；缺失时返回空表，由 schema.load 报错。
func (c *Checker) loadClients() map[string]clientInfo {
	if c.clients != nil {
		return c.clients
	}
	c.clients = map[string]clientInfo{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/registry/clients.yaml"))
	if err != nil {
		return c.clients
	}
	for name, raw := range asMapValue(doc["items"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		info := clientInfo{
			Name:   name,
			APIs:   stringList(item["apis"]),
			Status: stringValue(item["status"]),
		}
		if info.Status == "" {
			info.Status = "active"
		}
		info.Apps = map[string]string{}
		for kind, rawApp := range asMapValue(item["apps"]) {
			if app := asMapValue(rawApp); app != nil {
				info.Apps[kind] = stringValue(app["app"])
			}
		}
		c.clients[name] = info
	}
	return c.clients
}

// apiClients 返回全部 active 且声明 api 应用的 client。
func (c *Checker) apiClients() map[string]bool {
	out := map[string]bool{}
	for name, client := range c.loadClients() {
		if client.Status == "active" && client.hasApp("api") {
			out[name] = true
		}
	}
	return out
}

// webRouteClients 返回 active、声明 web 应用且对应 project app 声明 routes=feature.routes 的 client。
func (c *Checker) webRouteClients() map[string]bool {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/project.yaml"))
	if err != nil {
		return nil
	}
	apps, _ := asMap(doc["apps"])
	out := map[string]bool{}
	for name, client := range c.loadClients() {
		if client.Status != "active" || !client.hasApp("web") {
			continue
		}
		app, _ := asMap(apps[client.Apps["web"]])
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
	rel := "contracts/platform/registry/clients.yaml"
	apiByApp := map[string]string{}
	webByApp := map[string]string{}
	for _, name := range sortedKeysOf(clients) {
		client := clients[name]
		if client.Status != "active" && client.Status != "planned" {
			c.rulef("client-registry", "%s: client %s status must be active or planned", rel, name)
			continue
		}
		if len(client.Apps) == 0 {
			c.rulef("client-registry", "%s: client %s must declare at least one app", rel, name)
			continue
		}
		for kind := range client.Apps {
			if kind != "api" && kind != "web" {
				c.rulef("client-registry", "%s: client %s app kind must be api or web, got %s", rel, name, kind)
			}
		}
		if client.Status == "planned" {
			continue
		}
		for _, kind := range sortedKeysOf(client.Apps) {
			appName := client.Apps[kind]
			app, _ := asMap(apps[appName])
			if app == nil {
				c.rulef("client-registry", "%s: client %s references unknown project app %s", rel, name, appName)
				continue
			}
			appKind, _ := app["kind"].(string)
			if appKind != kind {
				c.rulef("client-registry", "%s: client %s %s app %s must map to a kind=%s app, got %s", rel, name, kind, appName, kind, appKind)
				continue
			}
			switch kind {
			case "api":
				if appClient, _ := app["client"].(string); appClient != name {
					c.rulef("client-registry", "%s: client %s api app %s must declare client %q, got %q", rel, name, appName, name, appClient)
				}
				if prev := apiByApp[appName]; prev != "" {
					c.rulef("client-registry", "%s: clients %s and %s both map to api app %s", rel, prev, name, appName)
				}
				apiByApp[appName] = name
			case "web":
				if routes, _ := app["routes"].(string); routes != "feature.routes" {
					c.rulef("client-registry", "%s: client %s web app %s must declare routes=feature.routes", rel, name, appName)
				}
				if prev := webByApp[appName]; prev != "" {
					c.rulef("client-registry", "%s: clients %s and %s both map to web app %s", rel, prev, name, appName)
				}
				webByApp[appName] = name
			}
		}
		if client.hasApp("web") {
			if len(client.APIs) == 0 {
				c.rulef("client-registry", "%s: client %s requires non-empty apis", rel, name)
			}
			for _, api := range client.APIs {
				target, ok := clients[api]
				if !ok || target.Status != "active" || !target.hasApp("api") {
					c.rulef("client-registry", "%s: client %s api %s is not a declared api client", rel, name, api)
				}
			}
		} else if len(client.APIs) > 0 {
			c.rulef("client-registry", "%s: api-only client %s must not declare apis", rel, name)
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
			if !ok || info.Status != "active" || !info.hasApp("web") {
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
					if !client.hasApp("web") {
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
