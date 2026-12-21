// registry_inventory.go 校验 platform.registry.modules 与各契约文件的双向归属。
package check

import (
	"path/filepath"
	"sort"
	"strings"
)

type registryItem struct {
	ID     string
	Module string
	Client string
	Proto  string
}

// checkModuleInventory 校验 registry 索引不悬空、不遗漏，且 owner 与列表一致。
func (c *Checker) checkModuleInventory() {
	rel := "contracts/platform/registry.yaml"
	doc, err := c.loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		return
	}
	actual := c.loadRegistryItems()
	seen := map[string]map[string]string{}
	mark := func(kind, id, where string) bool {
		if seen[kind] == nil {
			seen[kind] = map[string]string{}
		}
		if prev, ok := seen[kind][id]; ok {
			c.rulef("module-inventory", "%s: %s %s is listed twice (%s and %s)", rel, kind, id, prev, where)
			return false
		}
		seen[kind][id] = where
		return true
	}
	modules := asMapValue(doc["modules"])
	for _, module := range sortedMapKeys(modules) {
		raw, _ := asMap(modules[module])
		where := "modules." + module
		clientSet := map[string]bool{}
		for _, ref := range stringList(raw["clients"]) {
			if name, ok := registryName(ref); ok {
				clientSet[name] = true
			}
		}
		checkItem := func(kind, id string) {
			item, ok := actual[kind][id]
			if !ok {
				c.rulef("module-inventory", "%s: %s.%s %s does not exist", rel, where, kind, id)
				return
			}
			if !mark(kind, id, where+"."+kind) {
				return
			}
			if item.Module != moduleRef(module) {
				c.rulef("module-inventory", "%s: %s.%s %s owner_module %s does not match module %s", rel, where, kind, id, item.Module, module)
			}
			if kind == "protocols" {
				client, ok := clientName(item.Client)
				if !ok {
					c.rulef("module-inventory", "%s: %s.%s %s has invalid owner_client %q", rel, where, kind, id, item.Client)
				} else if !clientSet[client] {
					c.rulef("module-inventory", "%s: %s.%s %s owner_client %s is not in modules.%s.clients", rel, where, kind, id, item.Client, module)
				}
			}
		}
		protocols := asMapValue(raw["protocols"])
		for _, proto := range sortedMapKeys(protocols) {
			for _, id := range stringList(protocols[proto]) {
				if item, ok := actual["protocols"][id]; ok && item.Proto != proto {
					c.rulef("module-inventory", "%s: %s.protocols.%s %s belongs to protocol %s", rel, where, proto, id, item.Proto)
				}
				checkItem("protocols", id)
			}
		}
		for _, kind := range []string{"services", "lifecycles", "queries", "entities", "tables", "enums"} {
			for _, id := range stringList(raw[kind]) {
				checkItem(kind, id)
			}
		}
	}
	for kind, items := range actual {
		if kind == "pages" || kind == "flows" || kind == "iframes" || kind == "popups" {
			continue
		}
		for id := range items {
			if seen[kind] == nil || seen[kind][id] == "" {
				c.rulef("module-inventory", "%s: %s %s is missing from modules.*.%s", rel, kind, id, kind)
			}
		}
	}
}

// checkClientInventory 校验 clients.pages/flows/protocols 与 owner_client 的双向归属。
func (c *Checker) checkClientInventory() {
	rel := "contracts/platform/registry.yaml"
	doc, err := c.loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		return
	}
	actual := c.loadRegistryItems()
	seen := map[string]map[string]string{}
	mark := func(kind, id, where string) bool {
		if seen[kind] == nil {
			seen[kind] = map[string]string{}
		}
		if prev, ok := seen[kind][id]; ok {
			c.rulef("client-inventory", "%s: %s %s is listed twice (%s and %s)", rel, kind, id, prev, where)
			return false
		}
		seen[kind][id] = where
		return true
	}
	clients := asMapValue(doc["clients"])
	for _, client := range sortedMapKeys(clients) {
		raw, _ := asMap(clients[client])
		where := "clients." + client
		checkItem := func(kind, id string) {
			item, ok := actual[kind][id]
			if !ok {
				c.rulef("client-inventory", "%s: %s.%s %s does not exist", rel, where, kind, id)
				return
			}
			if !mark(kind, id, where+"."+kind) {
				return
			}
			name, ok := clientName(item.Client)
			if !ok || name != client {
				c.rulef("client-inventory", "%s: %s.%s %s owner_client %s does not match client %s", rel, where, kind, id, item.Client, client)
			}
		}
		for _, kind := range []string{"pages", "iframes", "popups"} {
			for _, id := range stringList(raw[kind]) {
				checkItem(kind, id)
			}
		}
		for _, id := range stringList(raw["flows"]) {
			checkItem("flows", id)
		}
		protocols := asMapValue(raw["protocols"])
		for _, proto := range sortedMapKeys(protocols) {
			for _, id := range stringList(protocols[proto]) {
				if item, ok := actual["protocols"][id]; ok && item.Proto != proto {
					c.rulef("client-inventory", "%s: %s.protocols.%s %s belongs to protocol %s", rel, where, proto, id, item.Proto)
				}
				checkItem("protocols", id)
			}
		}
	}
	for _, kind := range []string{"pages", "iframes", "popups", "flows", "protocols"} {
		for id := range actual[kind] {
			if seen[kind] == nil || seen[kind][id] == "" {
				c.rulef("client-inventory", "%s: %s %s is missing from clients.*.%s", rel, kind, id, kind)
			}
		}
	}
}

// loadRegistryItems 扫描可被 registry 索引的契约文件。
func (c *Checker) loadRegistryItems() map[string]map[string]registryItem {
	out := map[string]map[string]registryItem{}
	add := func(kind string, item registryItem) {
		if out[kind] == nil {
			out[kind] = map[string]registryItem{}
		}
		out[kind][item.ID] = item
	}
	scan := func(kind, dir string) {
		for _, file := range walkYAML(c.root, dir) {
			if strings.HasSuffix(file, "/_base.yaml") {
				continue
			}
			doc, err := c.loadYAML(file)
			if err != nil {
				continue
			}
			id, _ := doc["id"].(string)
			if id == "" {
				continue
			}
			module, _ := doc["owner_module"].(string)
			client, _ := doc["owner_client"].(string)
			add(kind, registryItem{ID: id, Module: module, Client: client})
		}
	}
	scan("pages", "contracts/features/pages")
	scan("iframes", "contracts/features/iframes")
	scan("popups", "contracts/features/popups")
	scan("flows", "contracts/features/flows")
	for _, file := range walkYAML(c.root, "contracts/capabilities/protocols") {
		if strings.Contains(filepath.ToSlash(file), "/protocols/external/") {
			continue
		}
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		id, _ := doc["id"].(string)
		if id == "" {
			continue
		}
		parts := strings.Split(id, ".")
		proto := ""
		if len(parts) >= 4 {
			proto = parts[2]
		}
		module, _ := doc["owner_module"].(string)
		client, _ := doc["owner_client"].(string)
		add("protocols", registryItem{ID: id, Module: module, Client: client, Proto: proto})
	}
	scan("services", "contracts/capabilities/services")
	scan("lifecycles", "contracts/capabilities/lifecycles")
	scan("queries", "contracts/data/queries")
	scan("entities", "contracts/data/entities")
	scan("tables", "contracts/data/tables")
	scan("enums", "contracts/data/enums")
	return out
}

// sortedMapKeys 返回 map 的稳定排序键。
func sortedMapKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
