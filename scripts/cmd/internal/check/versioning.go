// versioning.go 校验 HTTP 版本集合、兼容命令与弃用头引用。
package check

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
)

func (c *Checker) checkVersioning() {
	path := filepath.Join(c.root, "contracts/platform/protocol/http/versioning.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	versions := map[string]bool{}
	for _, file := range glob(c.root, "contracts/capabilities/protocols/http/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		mount, _ := asMap(doc["mount"])
		if version, _ := mount["api_version"].(string); version != "" {
			versions[version] = true
		}
	}
	api, _ := asMap(doc["api"])
	supported := map[string]bool{}
	for _, raw := range asList(api["supported"]) {
		if version, _ := raw.(string); version != "" {
			if supported[version] {
				c.rulef("versioning-refs", "%s: duplicate supported version %s", rel, version)
			}
			supported[version] = true
		}
	}
	if len(supported) == 0 {
		c.rulef("versioning-refs", "%s: api.supported must not be empty", rel)
	}
	current, _ := api["current"].(string)
	if current != "" && !supported[current] {
		c.rulef("versioning-refs", "%s: api.current %s is not in api.supported", rel, current)
	}
	for version := range versions {
		if !supported[version] {
			c.rulef("versioning-refs", "%s: mount.api_version %s is not in api.supported", rel, version)
		}
	}
	for version := range supported {
		if !versions[version] {
			c.rulef("versioning-refs", "%s: supported version %s has no HTTP mount", rel, version)
		}
	}
	c.checkProjectHTTPVersions(rel, supported)

	detection, _ := asMap(doc["detection"])
	targets := makeTargets(filepath.Join(c.root, "Makefile"))
	for _, key := range []string{"command", "baseline_command"} {
		command, _ := detection[key].(string)
		target := makeCommandTarget(command)
		if len(targets) > 0 && target != "" && !targets[target] {
			c.rulef("versioning-refs", "%s: detection.%s target %s is not in Makefile", rel, key, target)
		}
	}
	headers := map[string]bool{}
	if conventions, err := loadYAML(filepath.Join(c.root, "contracts/platform/protocol/http/headers.yaml")); err == nil {
		for _, raw := range asList(conventions["response"]) {
			item, _ := asMap(raw)
			if name, _ := item["name"].(string); name != "" {
				headers[name] = true
			}
		}
	}
	compat, _ := asMap(doc["compatibility"])
	seen := map[string]bool{}
	for i, raw := range asList(compat["accepted_breaking_changes"]) {
		item, _ := asMap(raw)
		id, _ := item["id"].(string)
		if id == "" {
			c.rulef("versioning-refs", "%s: accepted_breaking_changes[%d] requires id", rel, i)
			continue
		}
		if seen[id] {
			c.rulef("versioning-refs", "%s: duplicate accepted breaking change %s", rel, id)
		}
		seen[id] = true
		for _, rawScope := range asList(item["scope"]) {
			scope, _ := rawScope.(string)
			if scope != "" && !supported[scope] {
				c.rulef("versioning-refs", "%s: accepted breaking change %s scope %s is not in api.supported", rel, id, scope)
			}
		}
	}
	deprecation, _ := asMap(doc["deprecation"])
	for _, raw := range asList(deprecation["headers"]) {
		item, _ := asMap(raw)
		if name, _ := item["name"].(string); name != "" && !headers[name] {
			c.rulef("versioning-refs", "%s: deprecation header %s is not registered in platform.http.headers.response", rel, name)
		}
		format, _ := item["format"].(string)
		example, _ := item["example"].(string)
		switch format {
		case "RFC9745":
			value, ok := strings.CutPrefix(example, "@")
			if _, err := strconv.ParseInt(value, 10, 64); !ok || err != nil {
				c.rulef("versioning-refs", "%s: deprecation header %s example must be @<unix-seconds>", rel, item["name"])
			}
		case "HTTP-date":
			if _, err := http.ParseTime(example); err != nil {
				c.rulef("versioning-refs", "%s: deprecation header %s example must be HTTP-date", rel, item["name"])
			}
		default:
			c.rulef("versioning-refs", "%s: deprecation header %s has unknown format %q", rel, item["name"], format)
		}
	}
	if days, ok := toInt(deprecation["min_window_days"]); ok && days < 90 {
		c.rulef("versioning-refs", "%s: deprecation.min_window_days must be >= 90", rel)
	}
}

// checkProjectHTTPVersions 校验 project.yaml 的 api app include 只使用 supported 版本且不混版本。
func (c *Checker) checkProjectHTTPVersions(rel string, supported map[string]bool) {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/project.yaml"))
	if err != nil {
		return
	}
	idVersion := map[string]string{}
	for _, file := range glob(c.root, "contracts/capabilities/protocols/http/*.yaml") {
		httpDoc, err := loadYAML(file)
		if err != nil {
			continue
		}
		id, _ := httpDoc["id"].(string)
		mount, _ := asMap(httpDoc["mount"])
		version, _ := mount["api_version"].(string)
		if id != "" && version != "" {
			idVersion[id] = version
		}
	}
	apps, _ := asMap(doc["apps"])
	for name, raw := range apps {
		app, _ := asMap(raw)
		if kind, _ := app["kind"].(string); kind != "api" {
			continue
		}
		appVersion := ""
		for _, rawInclude := range asList(app["includes"]) {
			include, _ := rawInclude.(string)
			if include == "" {
				continue
			}
			version := idVersion[include]
			if version == "" {
				c.rulef("versioning-refs", "contracts/project.yaml: app %s include %s must declare mount.api_version", name, include)
				continue
			}
			if !supported[version] {
				c.rulef("versioning-refs", "contracts/project.yaml: app %s include %s version %s is not in api.supported", name, include, version)
			}
			if appVersion == "" {
				appVersion = version
			} else if appVersion != version {
				c.rulef("versioning-refs", "contracts/project.yaml: app %s mixes versions %s and %s", name, appVersion, version)
			}
		}
	}
	_ = rel
}
