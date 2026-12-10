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

	"gopkg.in/yaml.v3"
)

type route struct {
	Method      string
	Path        string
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
	Permissions []string
	Audit       bool
	RateLimit   *struct {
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
	bindings, err := loadBindings(filepath.Join(root, "contracts/platform/security/access.yaml"))
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(root, "contracts/capabilities/protocols/http/*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	routes := []route{}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		mount, _ := asMap(doc["mount"])
		basePath, _ := mount["path"].(string)
		ownerClient, _ := doc["owner_client"].(string)
		ownerModule, _ := doc["owner_module"].(string)
		stability, _ := doc["stability"].(string)
		paths, _ := asMap(doc["paths"])
		for relPath, rawItem := range paths {
			item, _ := asMap(rawItem)
			for method, rawOp := range item {
				op, _ := asMap(rawOp)
				service, _ := op["service"].(string)
				fullPath := strings.TrimRight(basePath, "/") + relPath
				if fullPath == "" {
					fullPath = "/"
				}
				r := route{
					Method:      strings.ToUpper(method),
					Path:        fullPath,
					Service:     service,
					Owner:       short(ownerClient) + "/" + short(ownerModule),
					Auth:        "no",
					Permissions: "",
					Audit:       "no",
					RateLimit:   "",
					Success:     statuses(op, true),
					Errors:      errorsOf(op),
					Deprecated:  boolText(stability == "deprecated"),
				}
				if hasAuthHeader(op) {
					r.Auth = "yes"
				}
				if b, ok := bindings[service]; ok {
					r.Permissions = strings.Join(b.Permissions, ", ")
					r.Audit = boolText(b.Audit)
					if b.RateLimit != nil {
						r.RateLimit = fmt.Sprintf("%d/%ds", b.RateLimit.Requests, b.RateLimit.WindowSeconds)
					}
				}
				routes = append(routes, r)
			}
		}
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Path != routes[j].Path {
			return routes[i].Path < routes[j].Path
		}
		return routes[i].Method < routes[j].Method
	})
	var b strings.Builder
	b.WriteString("# HTTP 路由总览\n\n")
	b.WriteString("> 本文件由 `make gen-http-routes` 生成，禁止手改。来源：`contracts/capabilities/protocols/http/*.yaml` + `contracts/platform/security/access.yaml`。\n> `errors` 列只列 operation 声明的业务错误；平台基线错误不逐行展开。\n\n")
	b.WriteString("| method | path | service | owner | auth | permissions | audit | rate_limit | success | errors | deprecated |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, r := range routes {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n",
			esc(r.Method), esc(r.Path), esc(r.Service), esc(r.Owner), esc(r.Auth),
			esc(r.Permissions), esc(r.Audit), esc(r.RateLimit), esc(r.Success), esc(r.Errors), esc(r.Deprecated))
	}
	return []byte(b.String()), nil
}

func loadBindings(path string) (map[string]binding, error) {
	doc, err := loadYAML(path)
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
		for _, rawPerm := range asList(item["permissions"]) {
			if perm, _ := rawPerm.(string); perm != "" {
				b.Permissions = append(b.Permissions, perm)
			}
		}
		b.Audit, _ = item["audit"].(bool)
		if rawLimit, ok := asMap(item["rate_limit"]); ok {
			b.RateLimit = &struct {
				Requests      int `yaml:"requests"`
				WindowSeconds int `yaml:"window_seconds"`
			}{}
			b.RateLimit.Requests, _ = toInt(rawLimit["requests"])
			b.RateLimit.WindowSeconds, _ = toInt(rawLimit["window_seconds"])
		}
		out[target] = b
	}
	return out, nil
}

func hasAuthHeader(op map[string]any) bool {
	request, _ := asMap(op["request"])
	for _, raw := range asList(request["headers"]) {
		header, _ := asMap(raw)
		if name, _ := header["name"].(string); strings.EqualFold(name, "Authorization") {
			return true
		}
	}
	return false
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

func errorsOf(op map[string]any) string {
	response, _ := asMap(op["response"])
	seen := map[string]bool{}
	out := []string{}
	for _, raw := range response {
		resp, _ := asMap(raw)
		for _, rawErr := range asList(resp["errors"]) {
			item, _ := asMap(rawErr)
			if id, _ := item["error"].(string); id != "" && !seen[id] {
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
