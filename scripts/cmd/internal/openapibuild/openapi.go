// Package openapibuild 把 contracts/project.yaml 声明的 HTTP 契约合并为 OpenAPI 3.1 spec。
package openapibuild

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
	"go.yaml.in/yaml/v4"
)

type project struct {
	Project struct {
		Name    string `yaml:"name"`
		Version string `yaml:"version"`
	} `yaml:"project"`
	Apps map[string]struct {
		Kind      string   `yaml:"kind"`
		Client    string   `yaml:"client"`
		TimeoutMS int      `yaml:"timeout_ms"`
		Includes  []string `yaml:"includes"`
		Generated struct {
			Spec   string `yaml:"spec"`
			Server string `yaml:"server"`
		} `yaml:"generated"`
	} `yaml:"apps"`
}

// Build 合并 project.yaml 声明的 api app，返回 spec 路径 -> OpenAPI 3.1 YAML。
func Build(root string) (map[string][]byte, error) {
	pj, err := loadProject(filepath.Join(root, "contracts/project.yaml"))
	if err != nil {
		return nil, err
	}
	httpFiles, err := globYAML(filepath.Join(root, "contracts/capabilities/protocols/http"))
	if err != nil {
		return nil, err
	}
	customTypeIdx, err := loadCustomTypes(root)
	if err != nil {
		return nil, err
	}
	enumIdx, err := loadEnums(root)
	if err != nil {
		return nil, err
	}
	entityIdx, err := loadEntities(root, enumIdx, customTypeIdx)
	if err != nil {
		return nil, err
	}
	entityNames := map[string]string{}
	for short, name := range entityIdx.nameByFile {
		entityNames["data.entities."+short] = name
	}
	policy, err := loadHTTPPolicy(root)
	if err != nil {
		return nil, err
	}
	routeVersion, routeAuth, err := loadHTTPRouteIndex(root)
	if err != nil {
		return nil, err
	}
	openAPIVersion, err := openapispec.PlatformOpenAPIVersion(root)
	if err != nil {
		return nil, err
	}
	byID := map[string]map[string]any{}
	fileOwnerByID := map[string]string{}
	fileStabilityByID := map[string]string{}
	for _, file := range httpFiles {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		id, _ := doc["id"].(string)
		if id != "" {
			fileOwnerByID[id], _ = doc["owner_client"].(string)
			fileStabilityByID[id], _ = doc["stability"].(string)
			authRequired := httpAuthRequired(doc, routeVersion, routeAuth)
			if err := openapispec.NormalizeHTTPDocument(doc, httpTypeResolver(customTypeIdx), false, openapispec.HTTPNormalizeOptions{TransportHeaders: policy.TransportHeaders, BodyTypes: policy.BodyTypes, ResponseNames: policy.ResponseNames(), Version: routeVersion, AuthRequired: authRequired, EntityNames: entityNames}); err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
			byID[id] = doc
		}
	}
	catalog, err := i18nusage.Load(root)
	if err != nil {
		return nil, err
	}
	errorInfos, err := loadErrorInfo(root, policy, catalog)
	if err != nil {
		return nil, err
	}
	commonByStatus, err := loadCommonErrors(root, policy, catalog)
	if err != nil {
		return nil, err
	}
	typeIdx, err := loadServiceTypes(root, customTypeIdx, enumIdx, entityIdx)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	knownTypes := map[string]bool{}
	for name := range typeIdx {
		knownTypes[name] = true
	}
	eventIdx, err := loadQueueEventPayloads(root, customTypeIdx, enumIdx, knownTypes, entityIdx)
	if err != nil {
		return nil, err
	}
	for appName, app := range pj.Apps {
		if app.Kind != "api" || app.Generated.Spec == "" {
			continue
		}
		spec := map[string]any{
			"openapi": openAPIVersion,
			"info": map[string]any{
				"title":   pj.Project.Name + " " + appName + " API",
				"version": pj.Project.Version,
			},
			"paths":      map[string]any{},
			"components": map[string]any{},
		}
		paths := spec["paths"].(map[string]any)
		components := spec["components"].(map[string]any)
		if app.Client == "" {
			return nil, fmt.Errorf("app %s: client required for api apps", appName)
		}
		client := strings.TrimPrefix(app.Client, "platform.registry.clients.")
		if !containsString(policy.Clients, client) {
			return nil, fmt.Errorf("app %s: client %q is not declared in platform.registry.clients", appName, app.Client)
		}
		if app.TimeoutMS <= 0 {
			return nil, fmt.Errorf("app %s: timeout_ms must be a positive integer", appName)
		}
		if routeVersion == "" {
			if len(app.Includes) > 0 {
				return nil, fmt.Errorf("app %s: cap.routes.http version is required", appName)
			}
		} else {
			spec["servers"] = []any{map[string]any{"url": "/" + routeVersion}}
		}
		policyComponents := openapispec.PlatformHTTPComponents(policy)
		mergeMap(components, policyComponents)
		deprecatedOps := map[string]bool{}
		for _, include := range app.Includes {
			doc := copyDoc(byID[include])
			if doc == nil {
				return nil, fmt.Errorf("app %s: include %s not found", appName, include)
			}
			filtered := map[string]any{}
			for path, rawItem := range asMap(doc["paths"]) {
				item := asMap(rawItem)
				outItem := map[string]any{}
				for method, rawOp := range item {
					op := asMap(rawOp)
					if op == nil {
						outItem[method] = rawOp
						continue
					}
					if strings.TrimPrefix(fileOwnerByID[include], "platform.registry.clients.") != client {
						continue
					}
					op["x-timeout-ms"] = app.TimeoutMS
					delete(op, "x-service-params")
					opDeprecated, _ := op["deprecated"].(bool)
					if fileStabilityByID[include] == "deprecated" || opDeprecated {
						op["deprecated"] = true
						deprecatedOps[path+"\x00"+method] = true
					}
					outItem[method] = op
				}
				if len(outItem) > 0 {
					filtered[path] = outItem
				}
			}
			mergeMap(paths, filtered)
			mergeMap(components, asMap(doc["components"]))
		}
		if err := ensureHTTPRefs(components, paths, typeIdx, entityIdx, enumIdx); err != nil {
			return nil, fmt.Errorf("app %s: %w", appName, err)
		}
		expandSchemas(components, typeIdx, enumIdx, entityIdx)
		schemas := asMap(components["schemas"])
		if schemas == nil {
			schemas = map[string]any{}
			components["schemas"] = schemas
		}
		for name, schema := range eventIdx {
			if _, exists := schemas[name]; exists {
				return nil, fmt.Errorf("app %s: event component %s collides with an existing schema", appName, name)
			}
			schemas[name] = schema
		}
		eventRefs := map[string]bool{}
		for _, schema := range eventIdx {
			collectSchemaRefs(schema, eventRefs)
		}
		for ref := range eventRefs {
			if _, exists := schemas[ref]; exists {
				continue
			}
			if def := typeIdx[ref]; def != nil {
				schemas[ref] = def
				continue
			}
			if def := entityIdx.byName[ref]; def != nil {
				schemas[ref] = def
				continue
			}
			return nil, fmt.Errorf("app %s: event schema references unknown component %s", appName, ref)
		}
		responses := asMap(asMap(components["responses"]))
		for _, path := range sortedKeys(paths) {
			item := asMap(paths[path])
			for method, rawOp := range item {
				op := asMap(rawOp)
				if op == nil {
					continue
				}
				resp := asMap(op["responses"])
				if resp == nil {
					resp = map[string]any{}
					op["responses"] = resp
				}
				effective := append([]int{}, policy.Always...)
				if len(asList(op["security"])) > 0 {
					effective = append(effective, policy.Secured...)
				}
				if op["requestBody"] != nil {
					effective = append(effective, policy.Body...)
				}
				if deprecatedOps[path+"\x00"+method] {
					effective = append(effective, policy.Deprecated...)
				}
				for _, status := range effective {
					key := fmt.Sprint(status)
					if existing, exists := resp[key]; exists {
						mergeBaselineCodes(existing, commonByStatus[status])
						continue
					}
					name, ok := policy.ResponseName(status)
					if !ok {
						return nil, fmt.Errorf("app %s: baseline status %d has no response mapping", appName, status)
					}
					if _, ok := responses[name]; !ok {
						return nil, fmt.Errorf("app %s: baseline error %d needs components.responses.%s", appName, status, name)
					}
					injected := map[string]any{"$ref": "#/components/responses/" + name}
					if codes := commonByStatus[status]; len(codes) > 0 {
						injected["x-error-codes"] = codes
					}
					resp[key] = injected
				}
				for status, rawResp := range resp {
					response := asMap(rawResp)
					if biz, ok := toInt(response["x-biz-code"]); ok {
						code, _ := strconv.Atoi(status)
						if code < 400 {
							delete(response, "x-biz-code")
						} else {
							id := errorByStatusCode(policy, code, biz)
							if id == "" {
								return nil, fmt.Errorf("app %s: %s %s %s: status %d + biz code %d has no error", appName, method, path, status, code, biz)
							}
							response["x-error-codes"] = mergeErrorCodeItem(response["x-error-codes"], id)
							delete(response, "x-biz-code")
						}
					}
					if rawCodes, ok := response["x-biz-codes"]; ok {
						code, _ := strconv.Atoi(status)
						for _, rawVariant := range asList(rawCodes) {
							variant := asMap(rawVariant)
							biz, _ := toInt(variant["code"])
							id := errorByStatusCode(policy, code, biz)
							if id == "" {
								return nil, fmt.Errorf("app %s: %s %s %s: status %d + biz code %d has no error", appName, method, path, status, code, biz)
							}
							response["x-error-codes"] = mergeErrorCodeItem(response["x-error-codes"], id)
						}
						delete(response, "x-biz-codes")
					}
					rawCodes, ok := response["x-error-codes"]
					if !ok {
						continue
					}
					if err := expandErrorCodes(response, rawCodes, errorInfos); err != nil {
						return nil, fmt.Errorf("app %s: %s %s %s: %w", appName, method, path, status, err)
					}
				}
				item[method] = op
			}
			paths[path] = item
		}
		if err := wrapResponseEnvelopes(components, paths); err != nil {
			return nil, fmt.Errorf("app %s: %w", appName, err)
		}
		stripGeneratedExtensions(spec)
		if err := openapispec.Validate(spec); err != nil {
			return nil, fmt.Errorf("app %s: %w", appName, err)
		}
		b, err := marshal(spec)
		if err != nil {
			return nil, err
		}
		if bytes.Contains(b, []byte("_types.")) {
			return nil, fmt.Errorf("%s: generated OpenAPI must not contain source-only _types references", app.Generated.Spec)
		}
		if err := validateOpenAPI(b); err != nil {
			return nil, fmt.Errorf("%s: %w", app.Generated.Spec, err)
		}
		out[app.Generated.Spec] = b
	}
	return out, nil
}

// stripGeneratedExtensions 删除契约内部元数据；生成物只输出标准 OpenAPI、错误码清单与状态默认消息。
func stripGeneratedExtensions(spec map[string]any) {
	var walk func(any)
	walk = func(v any) {
		switch value := v.(type) {
		case map[string]any:
			for key := range value {
				if strings.HasPrefix(key, "x-") && key != "x-error-codes" && key != "x-response-msg" {
					delete(value, key)
				}
			}
			for _, child := range value {
				walk(child)
			}
		case []any:
			for _, child := range value {
				walk(child)
			}
		}
	}
	walk(spec)
}

func copyValue(v any) any {
	switch value := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, child := range value {
			out[key] = copyValue(child)
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, child := range value {
			out[i] = copyValue(child)
		}
		return out
	}
	return v
}

func copyDoc(doc map[string]any) map[string]any {
	if doc == nil {
		return nil
	}
	return copyValue(doc).(map[string]any)
}

type httpPolicy = openapispec.HTTPPolicy

// loadHTTPPolicy 读取平台基线错误状态；解析只在 internal/spec 一处。
func loadHTTPPolicy(root string) (httpPolicy, error) {
	return openapispec.LoadHTTPPolicy(root)
}

// loadCommonErrors 按状态聚合 Common* 错误，供基线响应注入。
// 只输出错误 ID；maps_from 是源契约内部信息，不进入 OpenAPI 投影。
func loadCommonErrors(root string, policy openapispec.HTTPPolicy, catalog i18nusage.Catalog) (map[int][]any, error) {
	out := map[int][]any{}
	files, err := globYAML(filepath.Join(root, "contracts/platform/errors"))
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		module := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		if module == "_base" {
			module = "base"
		}
		for _, raw := range asList(doc["errors"]) {
			item := asMap(raw)
			code, _ := item["id"].(string)
			if !strings.HasPrefix(code, "Common") {
				continue
			}
			full := contractid.ErrorID(module, code)
			mapping, ok := policy.ErrorCodes.Errors[full]
			if !ok {
				continue
			}
			out[mapping.Status] = append(out[mapping.Status], map[string]any{
				"error":     full,
				"maps_from": []any{},
			})
		}
	}
	return out, nil
}

// mergeBaselineCodes 把基线 COMMON 错误并入已有 response 的 x-error-codes。
// 以 error ID 去重：源契约显式声明同一个 Common* 作为 internal 转换目标时不重复。
func mergeBaselineCodes(raw any, codes []any) {
	if len(codes) == 0 {
		return
	}
	response, ok := raw.(map[string]any)
	if !ok {
		return
	}
	existing, _ := response["x-error-codes"].([]any)
	seen := map[string]bool{}
	merged := make([]any, 0, len(codes)+len(existing))
	for _, item := range codes {
		if id := errorItemID(item); id != "" && !seen[id] {
			seen[id] = true
			merged = append(merged, item)
		}
	}
	for _, item := range existing {
		id := errorItemID(item)
		if id != "" && seen[id] {
			continue
		}
		if id != "" {
			seen[id] = true
		}
		merged = append(merged, item)
	}
	response["x-error-codes"] = merged
}

// errorItemID 读取 x-error-codes 条目里的错误 ID；兼容源对象与已展开投影。
func errorItemID(item any) string {
	switch value := item.(type) {
	case string:
		return value
	case map[string]any:
		if id, _ := value["error"].(string); id != "" {
			return id
		}
		if id, _ := value["code"].(string); id != "" {
			return id
		}
	}
	return ""
}

// errorByStatusCode 按 status+code 反查唯一的错误 ID。
func errorByStatusCode(policy openapispec.HTTPPolicy, status, code int) string {
	for full, mapping := range policy.ErrorCodes.Errors {
		if mapping.Status == status && mapping.Code == code {
			return full
		}
	}
	return ""
}

// mergeErrorCodeItem 把单个错误并入 x-error-codes 列表；已存在时保持原样。
func mergeErrorCodeItem(raw any, id string) []any {
	items := asList(raw)
	for _, item := range items {
		if errorItemID(item) == id {
			return items
		}
	}
	return append(items, map[string]any{"error": id, "maps_from": []any{}})
}

// errorInfo 是生成 OpenAPI x-error-codes 所需的错误元数据。
type errorInfo struct {
	BizCode int
	Message string
}

// loadErrorInfo 建立 platform.errors.* → biz_code/message 索引。
func loadErrorInfo(root string, policy openapispec.HTTPPolicy, catalog i18nusage.Catalog) (map[string]errorInfo, error) {
	out := map[string]errorInfo{}
	files, err := globYAML(filepath.Join(root, "contracts/platform/errors"))
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		module := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		if module == "_base" {
			module = "base"
		}
		for _, raw := range asList(doc["errors"]) {
			item := asMap(raw)
			code, _ := item["id"].(string)
			if code == "" {
				continue
			}
			if kind, _ := item["kind"].(string); kind != "wire" {
				continue
			}
			full := contractid.ErrorID(module, code)
			mapping, ok := policy.ErrorCodes.Errors[full]
			if !ok {
				continue
			}
			i18n, _ := item["i18n"].(string)
			out[full] = errorInfo{BizCode: mapping.Code, Message: catalog.Texts[i18n][catalog.DefaultLocale]}
		}
	}
	return out, nil
}

// expandErrorCodes 把源契约的 {error, maps_from} 清单转成 {code, biz_code, msg} 投影。
// maps_from 只用于契约内部转换校验，不暴露给 OpenAPI 消费者。
func expandErrorCodes(resp map[string]any, raw any, infos map[string]errorInfo) error {
	out := []any{}
	seen := map[string]bool{}
	for _, item := range asList(raw) {
		id := errorItemID(item)
		if id == "" {
			return fmt.Errorf("x-error-codes item must declare error")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		info, ok := infos[id]
		if !ok {
			return fmt.Errorf("x-error-codes references unknown %s", id)
		}
		out = append(out, map[string]any{
			"code":     id,
			"biz_code": info.BizCode,
			"msg":      info.Message,
		})
	}
	resp["x-error-codes"] = out
	return nil
}

func validateOpenAPI(b []byte) error {
	doc, err := openapi3.NewLoader().LoadFromData(b)
	if err != nil {
		return err
	}
	return doc.Validate(context.Background())
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func loadProject(path string) (*project, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p project
	if err := yaml.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &p, nil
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
	m, ok := normalizeYAMLKeys(raw).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: top-level map required", path)
	}
	return m, nil
}

func normalizeYAMLKeys(v any) any {
	switch value := v.(type) {
	case map[string]any:
		for key, child := range value {
			value[key] = normalizeYAMLKeys(child)
		}
		return value
	case map[any]any:
		out := map[string]any{}
		for key, child := range value {
			out[fmt.Sprint(key)] = normalizeYAMLKeys(child)
		}
		return out
	case []any:
		for i, child := range value {
			value[i] = normalizeYAMLKeys(child)
		}
		return value
	}
	return v
}

func globYAML(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".yaml" {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

func mergeMap(dst, src map[string]any) {
	for k, v := range src {
		if sm := asMap(v); sm != nil {
			if dm := asMap(dst[k]); dm != nil {
				mergeMap(dm, sm)
				dst[k] = dm
				continue
			}
		}
		dst[k] = v
	}
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func asList(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return nil
}

func stringList(v any) []string {
	var out []string
	for _, item := range asList(v) {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	case string:
		parsed, err := strconv.Atoi(n)
		return parsed, err == nil
	}
	return 0, false
}

func sortedBytesKeys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return unquoteStatusKeys(buf.Bytes()), nil
}

// unquoteStatusKeys 只去掉响应状态码键的引号："200": → 200:；
// 描述文本等字符串内容不受影响。
func unquoteStatusKeys(b []byte) []byte {
	lines := strings.Split(string(b), "\n")
	for i, line := range lines {
		if match := quotedStatusLine.FindStringSubmatch(line); match != nil {
			lines[i] = match[1] + match[2] + ":"
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

var quotedStatusLine = regexp.MustCompile(`^(\s*)"(\d{3})":$`)

func loadCustomTypes(root string) (map[string]contractspec.CustomValueType, error) {
	t, err := contractspec.LoadSharedTypes(filepath.Join(root, "contracts/_meta"))
	if err != nil {
		return nil, err
	}
	doc, err := contractspec.LoadCustomTypes(root, t.Targets.Dir, t.Targets.Glob, t.TypeFamilies)
	if err != nil {
		return nil, err
	}
	return doc.CustomTypes, nil
}

func loadServiceTypes(root string, customTypes map[string]contractspec.CustomValueType, enums map[string][]any, entities *entityIndex) (map[string]map[string]any, error) {
	shared, err := contractspec.LoadSharedTypes(filepath.Join(root, "contracts/_meta"))
	if err != nil {
		return nil, err
	}
	kinds := shared.Schemas
	raw := map[string]map[string]any{}
	files, err := globYAML(filepath.Join(root, "contracts/capabilities/services"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		for name, r := range asMap(doc["schemas"]) {
			if schema := asMap(r); schema != nil {
				if _, exists := raw[name]; exists {
					return nil, fmt.Errorf("duplicate schema name %s across service files; OpenAPI component names must be unique", name)
				}
				raw[name] = schema
			}
		}
	}
	known := map[string]bool{}
	for name := range raw {
		known[name] = true
	}
	out := map[string]map[string]any{}
	for name, node := range raw {
		schema, err := renderSchemaNode(node, customTypes, enums, known, kinds, entities)
		if err != nil {
			return nil, fmt.Errorf("schema %s: %w", name, err)
		}
		out[name] = schema
	}
	return out, nil
}

// loadQueueEventPayloads 把 cap.queues 中 kind=event 队列的 payload 投影成 OpenAPI components。
// 组件名：Event<QueueName>；command 队列不属于 HTTP 接口面，不投影。
func loadQueueEventPayloads(root string, customTypes map[string]contractspec.CustomValueType, enums map[string][]any, known map[string]bool, entities *entityIndex) (map[string]map[string]any, error) {
	shared, err := contractspec.LoadSharedTypes(filepath.Join(root, "contracts/_meta"))
	if err != nil {
		return nil, err
	}
	kinds := shared.Schemas
	// 只含部分契约的夹具/派生项目可能没有 queues 类型；没有模板就没有事件组件。
	if _, err := os.Stat(filepath.Join(root, "contracts/_meta/cap.queues.yaml")); os.IsNotExist(err) {
		return map[string]map[string]any{}, nil
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "cap.queues")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, schema.Targets.Dir, schema.Targets.Glob)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return map[string]map[string]any{}, nil
	}
	doc, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]any{}
	for _, raw := range asList(doc["queues"]) {
		queue := asMap(raw)
		if queue == nil {
			continue
		}
		kind, _ := queue["kind"].(string)
		if kind != "event" {
			continue
		}
		name, _ := queue["id"].(string)
		payload := eventPayloadSchema(queue["payload"])
		if name == "" || payload == nil {
			continue
		}
		component := "Event" + name
		if _, exists := out[component]; exists {
			return nil, fmt.Errorf("duplicate event component %s", component)
		}
		schema, err := renderSchemaNode(payload, customTypes, enums, known, kinds, entities)
		if err != nil {
			return nil, fmt.Errorf("queue %s: %w", name, err)
		}
		if summary, _ := queue["summary"].(string); summary != "" {
			schema["description"] = summary
		}
		out[component] = schema
	}
	return out, nil
}

// eventPayloadSchema 把 event payload 字段列表归一化为 object schema。
// command payload 是字段列表，不走 HTTP 组件投影。
func eventPayloadSchema(raw any) map[string]any {
	if node, ok := raw.(map[string]any); ok {
		return node
	}
	var properties []any
	for _, rawField := range asList(raw) {
		field := asMap(rawField)
		if field == nil {
			continue
		}
		prop := map[string]any{"id": field["id"], "description": field["description"]}
		if required, ok := field["required"]; ok {
			prop["required"] = required
		}
		if typ, ok := field["type"].(string); ok && typ != "" {
			prop["schema"] = map[string]any{"type": typ}
		}
		properties = append(properties, prop)
	}
	return map[string]any{"kind": "_types.schemas.object", "properties": properties}
}

func renderSchemaNode(node map[string]any, customTypes map[string]contractspec.CustomValueType, enums map[string][]any, known map[string]bool, kinds map[string]contractspec.SchemaKind, entities *entityIndex) (map[string]any, error) {
	kind, ok := contractspec.SchemaNodeKind(node, kinds)
	if !ok {
		return nil, fmt.Errorf("schema node must have exactly one of kind or type")
	}
	switch kind {
	case "object":
		propsOut := map[string]any{}
		var required []any
		for _, raw := range asList(node["properties"]) {
			prop := asMap(raw)
			if prop == nil {
				return nil, fmt.Errorf("properties: property must be an object")
			}
			name, _ := prop["id"].(string)
			if name == "" {
				return nil, fmt.Errorf("properties: property name required")
			}
			if _, dup := propsOut[name]; dup {
				return nil, fmt.Errorf("properties.%s: duplicate property", name)
			}
			child, err := renderSchemaNode(asMap(prop["schema"]), customTypes, enums, known, kinds, entities)
			if err != nil {
				return nil, fmt.Errorf("properties.%s: %w", name, err)
			}
			applyPropertyAnnotations(prop, child)
			propsOut[name] = child
			if v, _ := prop["required"].(bool); v {
				required = append(required, name)
			}
		}
		out := map[string]any{"type": "object", "additionalProperties": false, "properties": propsOut}
		if len(required) > 0 {
			out["required"] = required
		}
		return out, nil
	case "array":
		item, err := renderSchemaNode(asMap(node["items"]), customTypes, enums, known, kinds, entities)
		if err != nil {
			return nil, fmt.Errorf("items: %w", err)
		}
		out := map[string]any{"type": "array", "items": item}
		if v, ok := toInt(node["min_items"]); ok {
			out["minItems"] = v
		}
		if v, ok := toInt(node["max_items"]); ok {
			out["maxItems"] = v
		}
		return out, nil
	case "map":
		values, err := renderSchemaNode(asMap(node["values"]), customTypes, enums, known, kinds, entities)
		if err != nil {
			return nil, fmt.Errorf("values: %w", err)
		}
		out := map[string]any{"type": "object", "additionalProperties": values}
		if v, ok := toInt(node["min_items"]); ok {
			out["minProperties"] = v
		}
		if v, ok := toInt(node["max_items"]); ok {
			out["maxProperties"] = v
		}
		if patterns := stringList(node["key_patterns"]); len(patterns) == 1 {
			out["propertyNames"] = map[string]any{"pattern": patterns[0]}
		} else if len(patterns) > 1 {
			all := make([]any, 0, len(patterns))
			for _, pattern := range patterns {
				all = append(all, map[string]any{"pattern": pattern})
			}
			out["propertyNames"] = map[string]any{"allOf": all}
		}
		return out, nil
	case "scalar":
		typ, _ := node["type"].(string)
		return scalarSchema(typ, customTypes), nil
	case "ref":
		ref, _ := node["type"].(string)
		switch {
		case strings.HasPrefix(ref, "data.enums."):
			return map[string]any{"type": "string", "enum": enums[lastSegment(ref)]}, nil
		case strings.HasPrefix(ref, "data.entities."):
			return map[string]any{"$ref": "#/components/schemas/" + entities.nameFor(ref)}, nil
		default:
			name := ref
			if strings.HasPrefix(ref, "cap.services.") && strings.Contains(ref, ".schemas.") {
				name = lastSegment(ref)
			}
			if !known[name] {
				return nil, fmt.Errorf("unknown schema ref %s", ref)
			}
			return map[string]any{"$ref": "#/components/schemas/" + name}, nil
		}
	}
	return nil, fmt.Errorf("unknown schema kind")
}

// applyPropertyAnnotations 把槽位注解映射到 OpenAPI property schema。
// 注解只存在于 property 条目，schema 节点没有方向/可空/默认值语义。
func applyPropertyAnnotations(prop, out map[string]any) {
	if v, _ := prop["description"].(string); strings.TrimSpace(v) != "" {
		out["description"] = v
	}
	if v, _ := prop["nullable"].(bool); v {
		out["nullable"] = true
	}
	if v, _ := prop["read_only"].(bool); v {
		out["readOnly"] = true
	}
	if v, _ := prop["write_only"].(bool); v {
		out["writeOnly"] = true
	}
	if v, ok := prop["default"]; ok {
		out["default"] = v
	}
}

// httpTypeResolver 把 _types.basics.<name> 解析成 OpenAPI 标量 schema。
func httpTypeResolver(customTypes map[string]contractspec.CustomValueType) openapispec.TypeResolver {
	return func(name string) (map[string]any, error) {
		family := ""
		if class, customName, ok := contractspec.SplitTypeRef(name); ok && class == contractspec.TypeClassCustom {
			custom, ok := customTypes[customName]
			if !ok {
				return nil, fmt.Errorf("unknown type %s", name)
			}
			family, _, _ = custom.Basics()
		} else if fam, _, ok := contractspec.SplitBasicsRef(name); ok {
			family = fam
			if custom, ok := customTypes[family]; ok {
				family, _, _ = custom.Basics()
			}
		} else {
			return nil, fmt.Errorf("unknown type %s", name)
		}
		if family == "any" {
			return map[string]any{}, nil
		}
		if _, ok := customTypes[family]; !ok {
			switch family {
			case "string", "boolean", "integer", "float", "decimal", "datetime", "timestamp", "json", "bytes", "bit", "xml":
			default:
				return nil, fmt.Errorf("unknown type %s", name)
			}
		}
		return scalarSchema(name, customTypes), nil
	}
}

func scalarSchema(typ string, customTypes map[string]contractspec.CustomValueType) map[string]any {
	family, variant := "", ""
	var params map[string]any
	if class, name, ok := contractspec.SplitTypeRef(typ); ok && class == contractspec.TypeClassCustom {
		if nt, ok := customTypes[name]; ok {
			family, variant, _ = nt.Basics()
			params = nt.Params
		}
	} else if fam, v, ok := contractspec.SplitBasicsRef(typ); ok {
		family, variant = fam, v
	}
	if family == "" {
		family = typ
	}
	if nt, ok := customTypes[family]; ok {
		family, variant, _ = nt.Basics()
		params = nt.Params
	}
	out := map[string]any{}
	switch family {
	case "string":
		out["type"] = "string"
	case "integer":
		out["type"] = "integer"
	case "boolean":
		out["type"] = "boolean"
	case "timestamp":
		if variant == "long" {
			out["type"] = "integer"
			out["format"] = "int64"
		} else {
			out["type"] = "string"
			out["format"] = "date-time"
		}
	case "datetime":
		out["type"] = "string"
		out["format"] = "date-time"
	case "float", "decimal":
		out["type"] = "number"
	case "json":
		out["type"] = "object"
	case "bytes":
		out["type"] = "string"
		out["format"] = "byte"
	case "bit":
		out["type"] = "integer"
	case "xml":
		out["type"] = "string"
	case "any":
		// 任意 JSON 值：不写 type，避免把多态叶子收窄成 object。
	default:
		out["type"] = "object"
	}
	applyScalarParams(out, params)
	return out
}

func applyScalarParams(out map[string]any, params map[string]any) {
	for k, v := range params {
		switch k {
		case "min_len":
			out["minLength"] = v
		case "max_len":
			out["maxLength"] = v
		case "pattern":
			out["pattern"] = v
		case "min":
			out["minimum"] = v
		case "max":
			out["maximum"] = v
		case "default":
			out["default"] = v
		case "normalize":
			out["x-normalize"] = v
		}
	}
}

func loadEnums(root string) (map[string][]any, error) {
	files, _ := globYAML(filepath.Join(root, "contracts/data/enums"))
	out := map[string][]any{}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		for _, raw := range asList(doc["enums"]) {
			item := asMap(raw)
			name, _ := item["id"].(string)
			if name == "" {
				continue
			}
			var values []any
			for _, rawValue := range asList(item["values"]) {
				vm := asMap(rawValue)
				if v, _ := vm["value"].(string); v != "" {
					values = append(values, v)
				}
			}
			out[name] = values
		}
	}
	return out, nil
}

type entityIndex struct {
	byName     map[string]map[string]any
	nameByFile map[string]string
}

func (idx *entityIndex) nameFor(ref string) string {
	if idx == nil {
		return ""
	}
	return idx.nameByFile[lastSegment(ref)]
}

func (idx *entityIndex) defFor(ref string) map[string]any {
	if idx == nil {
		return nil
	}
	return idx.byName[idx.nameFor(ref)]
}

func loadEntities(root string, enums map[string][]any, customTypes map[string]contractspec.CustomValueType) (*entityIndex, error) {
	out := &entityIndex{byName: map[string]map[string]any{}, nameByFile: map[string]string{}}
	baseFields, err := loadEntityBaseFields(root)
	if err != nil {
		return nil, err
	}
	columns, err := loadTableColumns(root)
	if err != nil {
		return nil, err
	}
	files, err := globYAML(filepath.Join(root, "contracts/data/entities"))
	if err != nil {
		return nil, err
	}
	type rawEntity struct {
		short  string
		fields []any
	}
	var rawDocs []rawEntity
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		id, _ := doc["id"].(string)
		if id == "" || id == "data.entities.base" {
			continue
		}
		short := lastSegment(id)
		name := ""
		if model := asMap(doc["model"]); model != nil {
			name, _ = model["name"].(string)
		}
		if name == "" {
			return nil, fmt.Errorf("entity %s: model.name is required for OpenAPI component naming", id)
		}
		out.nameByFile[short] = name
		rawDocs = append(rawDocs, rawEntity{short: short, fields: mergeEntityFields(baseFields, asList(doc["fields"]))})
	}
	for _, raw := range rawDocs {
		out.byName[out.nameByFile[raw.short]] = entitySchema(raw.fields, enums, columns, customTypes, out)
	}
	return out, nil
}

type columnMeta struct {
	typ         string
	nullable    bool
	sensitivity string
	params      map[string]any
}

func loadEntityBaseFields(root string) ([]any, error) {
	doc, err := loadYAML(filepath.Join(root, "contracts/data/entities/_base.yaml"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return asList(doc["fields"]), nil
}

func loadTableColumns(root string) (map[string]columnMeta, error) {
	out := map[string]columnMeta{}
	files, err := globYAML(filepath.Join(root, "contracts/data/tables"))
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		id, _ := doc["id"].(string)
		if id == "" {
			continue
		}
		for _, raw := range asList(doc["columns"]) {
			column := asMap(raw)
			name, _ := column["id"].(string)
			typ, _ := column["type"].(string)
			nullable, _ := column["nullable"].(bool)
			sensitivity, _ := column["sensitivity"].(string)
			params := map[string]any{}
			for _, key := range []string{"min_len", "max_len", "pattern", "min", "max", "default", "normalize"} {
				if value, ok := column[key]; ok {
					params[key] = value
				}
			}
			if name != "" && typ != "" {
				out[id+".columns."+name] = columnMeta{typ: typ, nullable: nullable, sensitivity: sensitivity, params: params}
			}
		}
	}
	if err := resolveColumnMetaRefs(out); err != nil {
		return nil, err
	}
	return out, nil
}

// resolveColumnMetaRefs 把列类型引用解析为目标列的类型；列自身 nullable 保持不变。
func resolveColumnMetaRefs(columns map[string]columnMeta) error {
	resolved := map[string]columnMeta{}
	visiting := map[string]bool{}
	var resolve func(ref string) (columnMeta, error)
	resolve = func(ref string) (columnMeta, error) {
		if meta, ok := resolved[ref]; ok {
			return meta, nil
		}
		meta, ok := columns[ref]
		if !ok {
			return columnMeta{}, fmt.Errorf("column ref target %s not found", ref)
		}
		table, col, isRef := contractspec.SplitColumnRef(meta.typ)
		if !isRef {
			resolved[ref] = meta
			return meta, nil
		}
		if visiting[ref] {
			return columnMeta{}, fmt.Errorf("cyclic column ref at %s", ref)
		}
		visiting[ref] = true
		target, err := resolve(table + ".columns." + col)
		if err != nil {
			return columnMeta{}, err
		}
		delete(visiting, ref)
		meta.typ = target.typ
		params := map[string]any{}
		for key, value := range target.params {
			if key == "default" {
				continue // default 是列属性，不是类型形状
			}
			params[key] = value
		}
		for key, value := range meta.params {
			params[key] = value
		}
		meta.params = params
		resolved[ref] = meta
		return meta, nil
	}
	for ref := range columns {
		meta, err := resolve(ref)
		if err != nil {
			return err
		}
		columns[ref] = meta
	}
	return nil
}

func mergeEntityFields(base, own []any) []any {
	ownNames := map[string]bool{}
	for _, raw := range own {
		field := asMap(raw)
		if name, _ := field["id"].(string); name != "" {
			ownNames[name] = true
		}
	}
	out := make([]any, 0, len(base)+len(own))
	for _, raw := range base {
		field := asMap(raw)
		if name, _ := field["id"].(string); name != "" && !ownNames[name] {
			out = append(out, raw)
		}
	}
	return append(out, own...)
}

// collectSchemaRefs 收集 event schema 内的 component 引用，补齐事件依赖。
func collectSchemaRefs(schema map[string]any, refs map[string]bool) {
	if ref, _ := schema["$ref"].(string); ref != "" {
		refs[strings.TrimPrefix(ref, "#/components/schemas/")] = true
	}
	if props := asMap(schema["properties"]); props != nil {
		for _, raw := range props {
			if child := asMap(raw); child != nil {
				collectSchemaRefs(child, refs)
			}
		}
	}
	if items := asMap(schema["items"]); items != nil {
		collectSchemaRefs(items, refs)
	}
	if ap := asMap(schema["additionalProperties"]); ap != nil {
		collectSchemaRefs(ap, refs)
	}
	for _, key := range []string{"allOf", "oneOf", "anyOf"} {
		for _, raw := range asList(schema[key]) {
			if child := asMap(raw); child != nil {
				collectSchemaRefs(child, refs)
			}
		}
	}
}

func wrapResponseEnvelopes(components, paths map[string]any) error {
	schemas := asMap(components["schemas"])
	if schemas == nil {
		schemas = map[string]any{}
		components["schemas"] = schemas
	}
	for _, path := range sortedKeys(paths) {
		item := asMap(paths[path])
		for _, rawOp := range item {
			op := asMap(rawOp)
			if op == nil {
				continue
			}
			responses := asMap(op["responses"])
			if responses == nil {
				continue
			}
			for status, rawResp := range responses {
				resp := asMap(rawResp)
				if resp == nil {
					continue
				}
				code, ok := toInt(status)
				if !ok || code < 200 || code >= 300 || code == 204 {
					continue
				}
				content := asMap(resp["content"])
				if content == nil {
					continue
				}
				media := asMap(content["application/json"])
				if media == nil {
					continue
				}
				schema := asMap(media["schema"])
				if schema == nil {
					continue
				}
				ref, _ := schema["$ref"].(string)
				if !strings.HasPrefix(ref, "#/components/schemas/") {
					continue
				}
				dataName := strings.TrimPrefix(ref, "#/components/schemas/")
				envelopeName := "Api" + dataName + "Response"
				if _, exists := schemas[envelopeName]; !exists {
					schemas[envelopeName] = map[string]any{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []any{"code", "msg", "data"},
						"properties": map[string]any{
							"code": map[string]any{"type": "integer", "const": 0},
							"msg":  map[string]any{"type": "string"},
							"data": map[string]any{"$ref": "#/components/schemas/" + dataName},
						},
					}
				}
				media["schema"] = map[string]any{"$ref": "#/components/schemas/" + envelopeName}
			}
		}
	}
	return nil
}

// ensureHTTPRefs 递归补齐 operation/schema 引用到的 service schema、entity、enum 组件。
func ensureHTTPRefs(components, paths map[string]any, typeIdx map[string]map[string]any, entityIdx *entityIndex, enumIdx map[string][]any) error {
	schemas := asMap(components["schemas"])
	if schemas == nil {
		schemas = map[string]any{}
		components["schemas"] = schemas
	}
	for {
		refs := map[string]bool{}
		collectDocSchemaRefs(paths, refs)
		for _, raw := range schemas {
			if schema := asMap(raw); schema != nil {
				collectSchemaRefs(schema, refs)
				if xt, _ := schema["x-service-type"].(string); xt != "" {
					if def := typeIdx[lastSegment(xt)]; def != nil {
						collectSchemaRefs(def, refs)
					}
				}
			}
		}
		added := false
		for ref := range refs {
			if schemas[ref] != nil {
				continue
			}
			if def := typeIdx[ref]; def != nil {
				schemas[ref] = def
				added = true
				continue
			}
			if def := entityIdx.byName[ref]; def != nil {
				schemas[ref] = def
				added = true
				continue
			}
			for name, values := range enumIdx {
				if name == ref {
					schemas[ref] = map[string]any{"type": "string", "enum": values}
					added = true
					break
				}
			}
		}
		if !added {
			return nil
		}
	}
}

func collectDocSchemaRefs(v any, refs map[string]bool) {
	switch value := v.(type) {
	case map[string]any:
		if ref, _ := value["$ref"].(string); strings.HasPrefix(ref, "#/components/schemas/") {
			refs[strings.TrimPrefix(ref, "#/components/schemas/")] = true
		}
		for _, child := range value {
			collectDocSchemaRefs(child, refs)
		}
	case []any:
		for _, child := range value {
			collectDocSchemaRefs(child, refs)
		}
	}
}

func expandSchemas(components map[string]any, types map[string]map[string]any, enums map[string][]any, entities *entityIndex) {
	schemas := asMap(components["schemas"])
	known := map[string]bool{}
	for name := range schemas {
		known[name] = true
	}
	for _, schema := range schemas {
		if s := asMap(schema); s != nil {
			expandSchema(s, types, enums, entities, known, map[string]bool{})
		}
	}
}

func expandSchema(schema map[string]any, types map[string]map[string]any, enums map[string][]any, entities *entityIndex, known map[string]bool, seen map[string]bool) {
	if ref, _ := schema["x-service-type"].(string); ref != "" {
		name := lastSegment(ref)
		if def := types[name]; def != nil && !seen[name] {
			seen[name] = true
			for k, v := range def {
				schema[k] = v
			}
			expandSchema(schema, types, enums, entities, known, seen)
		}
	}
	if ref, _ := schema["x-enum"].(string); ref != "" {
		schema["type"] = "string"
		schema["enum"] = enums[lastSegment(ref)]
	}
	if ref, _ := schema["x-entity"].(string); ref != "" {
		if def := entities.defFor(ref); def != nil {
			for k, v := range def {
				schema[k] = v
			}
		}
	}
	if typ, _ := schema["type"].(string); strings.HasPrefix(typ, "data.enums.") {
		schema["type"] = "string"
		schema["enum"] = enums[lastSegment(typ)]
	}
	if typ, _ := schema["type"].(string); strings.HasPrefix(typ, "data.entities.") {
		delete(schema, "type")
		schema["$ref"] = "#/components/schemas/" + entities.nameFor(typ)
	}
	if typ, _ := schema["type"].(string); known[typ] {
		delete(schema, "type")
		schema["$ref"] = "#/components/schemas/" + typ
	}
	if items := asMap(schema["items"]); items != nil {
		expandSchema(items, types, enums, entities, known, seen)
	}
	if props := asMap(schema["properties"]); props != nil {
		for _, raw := range props {
			if child := asMap(raw); child != nil {
				expandSchema(child, types, enums, entities, known, seen)
			}
		}
	}
}

func entitySchema(fields []any, enums map[string][]any, columns map[string]columnMeta, customTypes map[string]contractspec.CustomValueType, entities *entityIndex) map[string]any {
	props := map[string]any{}
	var required []any
	for _, raw := range fields {
		f := asMap(raw)
		if f == nil {
			continue
		}
		if exported, ok := f["export"].(bool); ok && !exported {
			continue
		}
		source := asMap(f["source"])
		if asMap(source["join"]) != nil {
			continue
		}
		sensitivity, _ := f["sensitivity"].(string)
		var column columnMeta
		columnRef, _ := source["column"].(string)
		if columnRef != "" {
			column = columns[columnRef]
		}
		if sensitivity == "" {
			sensitivity = column.sensitivity
		}
		if sensitivity == "secret" {
			continue
		}
		name, _ := f["id"].(string)
		jsonName, _ := f["json_name"].(string)
		if jsonName == "" {
			jsonName = contractspec.SnakeCase(name)
		}
		if jsonName == "" {
			continue
		}
		typ, _ := f["type"].(string)
		derived := false
		nullable, hasNullable := f["nullable"].(bool)
		if typ == "" && column.typ != "" {
			typ = column.typ
			derived = true
			if !hasNullable {
				nullable = column.nullable
			}
		}
		if typ == "" {
			continue
		}
		sch := typeSchema(typ, enums, customTypes, entities)
		if derived && len(column.params) > 0 {
			applyScalarParams(sch, column.params)
		}
		if nullable {
			sch["nullable"] = true
		} else {
			required = append(required, jsonName)
		}
		if desc, _ := f["description"].(string); desc != "" {
			sch["description"] = desc
		}
		props[jsonName] = sch
	}
	out := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties":           props,
	}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

// genericArg 提取 `prefix<inner>` 的 inner；不匹配返回 false。
func genericArg(typ, prefix string) (string, bool) {
	if !strings.HasPrefix(typ, prefix+"<") || !strings.HasSuffix(typ, ">") {
		return "", false
	}
	return typ[len(prefix)+1 : len(typ)-1], true
}

// splitGenericArgs 按顶层逗号拆分泛型实参，忽略嵌套 <> 内的逗号。
func splitGenericArgs(inner string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range inner {
		switch r {
		case '<':
			depth++
		case '>':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(inner[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(inner[start:]))
}

func typeSchema(typ string, enums map[string][]any, customTypes map[string]contractspec.CustomValueType, entities *entityIndex) map[string]any {
	typ = strings.TrimPrefix(strings.TrimSpace(typ), "*")
	for _, container := range []string{"list", "set", "array"} {
		if inner, ok := genericArg(typ, "_types.structures."+container); ok {
			schema := map[string]any{"type": "array", "items": typeSchema(inner, enums, customTypes, entities)}
			if container == "set" {
				schema["uniqueItems"] = true
			}
			return schema
		}
	}
	if inner, ok := genericArg(typ, "_types.structures.map"); ok {
		args := splitGenericArgs(inner)
		value := args[len(args)-1]
		return map[string]any{"type": "object", "additionalProperties": typeSchema(value, enums, customTypes, entities)}
	}
	if strings.HasPrefix(typ, "List<") && strings.HasSuffix(typ, ">") {
		return map[string]any{"type": "array", "items": typeSchema(strings.TrimSuffix(strings.TrimPrefix(typ, "List<"), ">"), enums, customTypes, entities)}
	}
	family, variant, isBasics := contractspec.SplitBasicsRef(typ)
	if isBasics {
		if family == "timestamp" && variant == "long" {
			return map[string]any{"type": "integer", "format": "int64"}
		}
		return scalarSchema(family, customTypes)
	}
	if _, ok := customTypes[typ]; ok {
		return scalarSchema(typ, customTypes)
	}
	if strings.HasPrefix(typ, "data.enums.") {
		return map[string]any{"type": "string", "enum": enums[lastSegment(typ)]}
	}
	if strings.HasPrefix(typ, "data.entities.") {
		return map[string]any{"$ref": "#/components/schemas/" + entities.nameFor(typ)}
	}
	return scalarSchema(typ, customTypes)
}

func lastSegment(ref string) string {
	if i := strings.LastIndex(ref, "."); i >= 0 {
		return ref[i+1:]
	}
	return ref
}
