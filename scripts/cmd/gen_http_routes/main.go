// gen_http_routes 把 HTTP 契约 + 入口策略投影为路由总览。
//
// 只读 contracts/；生成物写 docs/contracts/generated/http-routes.md。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
	"gopkg.in/yaml.v3"
)

type route struct {
	Method      string
	Path        string
	Version     string
	Service     string
	Owner       string
	Auth        string
	Permissions string
	Audit       string
	RateLimit   string
	Success     string
	Errors      string
	Deprecated  string
}

type binding struct {
	Audit     bool
	RateLimit *struct {
		Requests      int `yaml:"requests"`
		WindowSeconds int `yaml:"window_seconds"`
	}
}

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "verify generated file is up to date")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	body, err := generate(abs)
	if err != nil {
		fail(err)
	}
	path := filepath.Join(abs, "docs/contracts/generated/http-routes.md")
	if *check {
		existing, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(existing, body) {
			fmt.Fprintln(os.Stderr, "gen-http-routes: generated file is stale; run make gen-http-routes")
			os.Exit(1)
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fail(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		fail(err)
	}
	fmt.Println("gen-http-routes: wrote", path)
}

func generate(root string) ([]byte, error) {
	bindings, err := loadBindings(root)
	if err != nil {
		return nil, err
	}
	httpPolicy, err := openapispec.LoadHTTPPolicy(root)
	if err != nil {
		return nil, err
	}
	policies, err := loadRoutes(filepath.Join(root, "contracts/capabilities/http_route.yaml"))
	if err != nil {
		return nil, err
	}
	type opDoc struct {
		Service    string
		Owner      string
		Op         map[string]any
		Deprecated bool
	}
	ops := map[string]opDoc{}
	files, err := filepath.Glob(filepath.Join(root, "contracts/capabilities/protocols/http/*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		ownerClient, _ := doc["owner_client"].(string)
		ownerModule, _ := doc["owner_module"].(string)
		stability, _ := doc["stability"].(string)
		paths, _ := asMap(doc["paths"])
		fallbackClient := short(ownerClient)
		for client, rawVersions := range paths {
			if client == "" {
				client = fallbackClient
			}
			versions, _ := asMap(rawVersions)
			for version, rawBusinesses := range versions {
				businesses, _ := asMap(rawBusinesses)
				for business, rawMethods := range businesses {
					methods, _ := asMap(rawMethods)
					for method, rawOp := range methods {
						op, _ := asMap(rawOp)
						service, _ := op["service"].(string)
						ops[client+"\x00"+version+"\x00"+business+"\x00"+method] = opDoc{Service: service, Owner: client + "/" + short(ownerModule), Op: op, Deprecated: stability == "deprecated"}
					}
				}
			}
		}
	}
	routes := []route{}
	for key, policy := range policies {
		client, version, business, method := splitRouteKey(key)
		op, ok := ops[client+"\x00"+version+"\x00"+business+"\x00"+method]
		if !ok {
			continue
		}
		r := route{
			Method:      strings.ToUpper(method),
			Path:        client + "/" + version + "/" + business,
			Version:     version,
			Service:     op.Service,
			Owner:       op.Owner,
			Auth:        policy.Auth,
			Permissions: strings.Join(policy.Permissions, ", "),
			Audit:       "no",
			Success:     statuses(op.Op, true),
			Errors:      errorsOf(op.Op, httpPolicy),
			Deprecated:  boolText(op.Deprecated),
		}
		if b, ok := bindings[op.Service]; ok {
			r.Audit = boolText(b.Audit)
			if b.RateLimit != nil {
				r.RateLimit = fmt.Sprintf("%d/%ds", b.RateLimit.Requests, b.RateLimit.WindowSeconds)
			}
		}
		routes = append(routes, r)
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Path != routes[j].Path {
			return routes[i].Path < routes[j].Path
		}
		return routes[i].Method < routes[j].Method
	})
	var b strings.Builder
	b.WriteString("# HTTP 路由总览\n\n")
	b.WriteString("> 本文件由 `make gen-http-routes` 生成，禁止手改。来源：`contracts/capabilities/http_route.yaml` + `contracts/capabilities/protocols/http/*.yaml` + `contracts/platform/security/access_audit.yaml`。\n> `errors` 列只列 operation 的 code 对应的业务错误；平台基线错误不逐行展开。\n\n")
	b.WriteString("| method | path | version | service | owner | auth | permissions | audit | rate_limit | success | errors | deprecated |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, r := range routes {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n",
			esc(r.Method), esc(r.Path), esc(r.Version), esc(r.Service), esc(r.Owner), esc(r.Auth),
			esc(r.Permissions), esc(r.Audit), esc(r.RateLimit), esc(r.Success), esc(r.Errors), esc(r.Deprecated))
	}
	return []byte(b.String()), nil
}

type routePolicy struct {
	Auth        string
	Permissions []string
}

// loadRoutes 读取 cap.http_route 的 client/version/业务路径/method → 策略。
func loadRoutes(path string) (map[string]routePolicy, error) {
	doc, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	policies := map[string]routePolicy{}
	paths, _ := asMap(doc["paths"])
	for client, rawVersions := range paths {
		versions, _ := asMap(rawVersions)
		for version, rawPaths := range versions {
			businessPaths, _ := asMap(rawPaths)
			for business, rawMethods := range businessPaths {
				methods, _ := asMap(rawMethods)
				for method, rawPolicy := range methods {
					policy, _ := asMap(rawPolicy)
					auth, _ := policy["auth"].(string)
					permissions := []string{}
					for _, rawPerm := range asList(policy["permissions"]) {
						if perm, _ := rawPerm.(string); perm != "" {
							permissions = append(permissions, perm)
						}
					}
					policies[routeKey(client, version, business, method)] = routePolicy{Auth: auth, Permissions: permissions}
				}
			}
		}
	}
	return policies, nil
}

func routeKey(client, version, business, method string) string {
	return client + "\x00" + version + "\x00" + business + "\x00" + method
}

func splitRouteKey(key string) (client, version, business, method string) {
	parts := strings.Split(key, "\x00")
	for len(parts) < 4 {
		parts = append(parts, "")
	}
	return parts[0], parts[1], parts[2], parts[3]
}

func loadBindings(root string) (map[string]binding, error) {
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/security/access_audit.yaml"))
	if err != nil {
		return nil, err
	}
	profiles, err := loadRateLimitProfiles(filepath.Join(root, "contracts/platform/configs.yaml"))
	if err != nil {
		return nil, err
	}
	out := map[string]binding{}
	for _, raw := range asList(doc["bindings"]) {
		item, _ := asMap(raw)
		target, _ := item["target"].(string)
		if target == "" {
			continue
		}
		b := binding{}
		if event, ok := item["event"].(string); ok && event != "" {
			b.Audit = true
		}
		if ref, ok := item["rate_limit"].(string); ok {
			if profile, ok := strings.CutPrefix(ref, "platform.configs.backend.security.rate_limit."); ok {
				if pair, ok := profiles[profile]; ok {
					b.RateLimit = &struct {
						Requests      int `yaml:"requests"`
						WindowSeconds int `yaml:"window_seconds"`
					}{Requests: pair[0], WindowSeconds: pair[1]}
				}
			}
		}
		out[target] = b
	}
	return out, nil
}

// loadRateLimitProfiles 从 platform.configs 读取 backend.security.rate_limit.<profile> 档。
func loadRateLimitProfiles(path string) (map[string][2]int, error) {
	doc, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	groups, _ := asMap(doc["backend"])
	out := map[string][2]int{}
	for group, raw := range groups {
		profile, ok := strings.CutPrefix(fmt.Sprint(group), "security.rate_limit.")
		if !ok {
			continue
		}
		var pair [2]int
		for _, rawParam := range asList(raw) {
			param, _ := asMap(rawParam)
			name, _ := param["name"].(string)
			value, _ := toInt(param["default"])
			switch name {
			case "requests":
				pair[0] = value
			case "window_seconds":
				pair[1] = value
			}
		}
		out[profile] = pair
	}
	return out, nil
}

func statuses(op map[string]any, success bool) string {
	response, _ := asMap(op["response"])
	out := []string{}
	for key := range response {
		code := 0
		if _, err := fmt.Sscanf(key, "%d", &code); err != nil {
			continue
		}
		if success && code >= 200 && code < 300 {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

func errorsOf(op map[string]any, policy openapispec.HTTPPolicy) string {
	byPair := map[string]string{}
	for full, mapping := range policy.ErrorCodes.Codes {
		byPair[fmt.Sprintf("%d/%d", mapping.Status, mapping.Code)] = full
	}
	response, _ := asMap(op["response"])
	seen := map[string]bool{}
	out := []string{}
	for status, raw := range response {
		for _, rawVariant := range asList(raw) {
			variant, _ := asMap(rawVariant)
			biz, ok := toInt(variant["code"])
			if !ok {
				continue
			}
			id := byPair[fmt.Sprintf("%s/%d", status, biz)]
			if id != "" && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

func loadYAML(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw any
	if err := yaml.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out, _ := normalize(raw).(map[string]any)
	if out == nil {
		return nil, fmt.Errorf("%s: top-level map required", path)
	}
	return out, nil
}

func normalize(v any) any {
	switch value := v.(type) {
	case map[string]any:
		for key, child := range value {
			value[key] = normalize(child)
		}
		return value
	case map[any]any:
		out := map[string]any{}
		for key, child := range value {
			out[fmt.Sprint(key)] = normalize(child)
		}
		return out
	case []any:
		for i, child := range value {
			value[i] = normalize(child)
		}
		return value
	}
	return v
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func toInt(v any) (int, bool) {
	switch value := v.(type) {
	case int:
		return value, true
	case int64:
		return int(value), true
	case float64:
		return int(value), true
	}
	return 0, false
}

func short(id string) string {
	if i := strings.LastIndex(id, "."); i >= 0 {
		return id[i+1:]
	}
	return id
}

func boolText(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

func esc(v string) string {
	return strings.ReplaceAll(v, "|", "\\|")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-http-routes:", err)
	os.Exit(1)
}
