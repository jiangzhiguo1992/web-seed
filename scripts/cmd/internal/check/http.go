// http.go 校验 cap.protocols.http 的 OpenAPI 绑定。
package check

import (
	"fmt"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

// allowedOperationExtensions 是 operation 允许的 x-* 扩展键。
var allowedOperationExtensions = map[string]bool{
	"x-contract-id": true, "x-service": true,
	"x-timeout-ms":     true,
	"x-service-params": true,
}

// httpOpInfo 是 scenario 校验所需的 operation 摘要。
type httpOpInfo struct {
	FileID        string
	Path          string
	Method        string
	Service       string
	Statuses      map[int]bool
	Codes         map[string]bool
	UsedBy        []string
	Query         map[string]bool
	RequiredQuery map[string]bool
	ResponseTypes map[int]string
	OwnerClient   string
	StatusErrors  map[int]map[string]bool
}

// httpPolicy 是 platform/protocol/http/*.yaml 中与 HTTP 绑定相关的硬约束。
type httpPolicy = openapispec.HTTPPolicy

// loadHTTPPolicy 读取平台基线错误状态与调用端；解析只在 internal/spec 一处。
func (c *Checker) loadHTTPPolicy() (httpPolicy, error) {
	return openapispec.LoadHTTPPolicy(c.root)
}

// apiApp 是 project.yaml 中参与 OpenAPI 生成的 api 应用。
type apiApp struct {
	Client   string
	Includes map[string]bool
}

// loadAPIApps 读取 project.yaml 的 api app；文件缺失时返回空集合。
func (c *Checker) loadAPIApps() map[string]apiApp {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/project.yaml"))
	if err != nil {
		return nil
	}
	out := map[string]apiApp{}
	apps, _ := asMap(doc["apps"])
	for name, raw := range apps {
		app, _ := asMap(raw)
		if kind, _ := app["kind"].(string); kind != "api" {
			continue
		}
		generated, _ := asMap(app["generated"])
		if spec, _ := generated["spec"].(string); spec == "" {
			continue
		}
		client, _ := app["client"].(string)
		includes := map[string]bool{}
		for _, rawInclude := range asList(app["includes"]) {
			if include, ok := rawInclude.(string); ok {
				includes[include] = true
			}
		}
		out[name] = apiApp{Client: client, Includes: includes}
	}
	return out
}

// validClients 返回 platform.registry.clients 中全部已登记 client 集合。
func (c *Checker) validClients() map[string]bool {
	return c.clientSet()
}

// containsInt 判断状态码是否在列表中。
func containsInt(list []int, value int) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// checkProjectApps 校验 project.yaml 的 api app 声明了合法的 client 与 timeout_ms。
// API 版本由 platform.http.versioning.api.current 统一声明。
func (c *Checker) checkProjectApps() {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/project.yaml"))
	if err != nil {
		c.rulef("schema.load", "contracts/project.yaml: %v", err)
		return
	}
	apps, _ := asMap(doc["apps"])
	specOwner := map[string]string{}
	for name, raw := range apps {
		app, _ := asMap(raw)
		if kind, _ := app["kind"].(string); kind != "api" {
			continue
		}
		generated, _ := asMap(app["generated"])
		spec, _ := generated["spec"].(string)
		if spec == "" {
			continue
		}
		if !strings.HasPrefix(spec, "openapi/") {
			c.rulef("schema.pattern", "contracts/project.yaml: app %s generated.spec must start with openapi/", name)
		}
		if prev, ok := specOwner[spec]; ok {
			c.rulef("schema.unique-names", "contracts/project.yaml: apps %s and %s share generated.spec %s", prev, name, spec)
		} else {
			specOwner[spec] = name
		}
		timeout, ok := toInt(app["timeout_ms"])
		if !ok || timeout <= 0 {
			c.rulef("http-version", "contracts/project.yaml: app %s timeout_ms must be a positive integer", name)
		}
		client, _ := app["client"].(string)
		if client == "" {
			c.rulef("http-client", "contracts/project.yaml: app %s requires client", name)
			continue
		}
		clientShort, ok := clientName(client)
		if !ok || !c.validClients()[clientShort] {
			c.rulef("http-client", "contracts/project.yaml: app %s client %q is not declared in platform.registry.clients", name, client)
		}
	}
}

// checkHTTPComponents 校验平台 HTTP 组件的外层结构；
// schemas 在平台侧是普通 OpenAPI 对象，在文件侧必须是单一 source 溯源。

func restoreJSONTypes(v any) {
	switch x := v.(type) {
	case map[string]any:
		if jt, ok := x["json_type"]; ok {
			if _, exists := x["type"]; !exists {
				x["type"] = jt
			}
			delete(x, "json_type")
		}
		for _, child := range x {
			restoreJSONTypes(child)
		}
	case []any:
		for _, child := range x {
			restoreJSONTypes(child)
		}
	}
}

func (c *Checker) checkHTTPComponents(components map[string]any, rel string, isPlatform bool) {
	if components == nil {
		return
	}
	restoreJSONTypes(components)
	sections := []string{"schemas", "responses", "parameters", "examples", "requestBodies", "headers", "securitySchemes", "links", "callbacks", "pathItems"}
	names := map[string]map[string]bool{}
	for _, section := range sections {
		names[section] = map[string]bool{}
		for name := range asMapValue(components[section]) {
			names[section][name] = true
		}
	}
	schemes := asMapValue(components["securitySchemes"])
	for name, raw := range schemes {
		scheme := asMapValue(raw)
		if scheme == nil {
			c.rulef("http-shared", "%s: components.securitySchemes.%s must be an object", rel, name)
			continue
		}
		if _, ref := scheme["$ref"]; ref {
			continue
		}
		typ, _ := scheme["type"].(string)
		if typ == "" {
			c.rulef("http-shared", "%s: components.securitySchemes.%s.type required", rel, name)
			continue
		}
		switch typ {
		case "http":
			if v, _ := scheme["scheme"].(string); strings.TrimSpace(v) == "" {
				c.rulef("http-shared", "%s: components.securitySchemes.%s.scheme required for http", rel, name)
			}
		case "apiKey":
			if v, _ := scheme["name"].(string); strings.TrimSpace(v) == "" {
				c.rulef("http-shared", "%s: components.securitySchemes.%s.name required for apiKey", rel, name)
			}
			if v, _ := scheme["in"].(string); v != "header" && v != "query" {
				c.rulef("http-shared", "%s: components.securitySchemes.%s.in must be header/query", rel, name)
			}
		case "oauth2":
			flows := asMapValue(scheme["flows"])
			if flows == nil {
				c.rulef("http-shared", "%s: components.securitySchemes.%s.flows required for oauth2", rel, name)
				continue
			}
			for flowName, rawFlow := range flows {
				flow := asMapValue(rawFlow)
				if flow == nil {
					c.rulef("http-shared", "%s: components.securitySchemes.%s.flows.%s must be an object", rel, name, flowName)
					continue
				}
				switch flowName {
				case "implicit":
					if v, _ := flow["authorizationUrl"].(string); strings.TrimSpace(v) == "" {
						c.rulef("http-shared", "%s: components.securitySchemes.%s.flows.%s.authorizationUrl required", rel, name, flowName)
					}
				case "password", "clientCredentials":
					if v, _ := flow["tokenUrl"].(string); strings.TrimSpace(v) == "" {
						c.rulef("http-shared", "%s: components.securitySchemes.%s.flows.%s.tokenUrl required", rel, name, flowName)
					}
				case "authorizationCode":
					if v, _ := flow["authorizationUrl"].(string); strings.TrimSpace(v) == "" {
						c.rulef("http-shared", "%s: components.securitySchemes.%s.flows.%s.authorizationUrl required", rel, name, flowName)
					}
					if v, _ := flow["tokenUrl"].(string); strings.TrimSpace(v) == "" {
						c.rulef("http-shared", "%s: components.securitySchemes.%s.flows.%s.tokenUrl required", rel, name, flowName)
					}
				default:
					c.rulef("http-shared", "%s: components.securitySchemes.%s.flows.%s is not an oauth2 flow", rel, name, flowName)
				}
				if flow["scopes"] == nil {
					c.rulef("http-shared", "%s: components.securitySchemes.%s.flows.%s.scopes required", rel, name, flowName)
				}
			}
		case "openIdConnect":
			if v, _ := scheme["openIdConnectUrl"].(string); strings.TrimSpace(v) == "" {
				c.rulef("http-shared", "%s: components.securitySchemes.%s.openIdConnectUrl required", rel, name)
			}
		case "mutualTLS":
		default:
			c.rulef("http-shared", "%s: components.securitySchemes.%s.type %q is not supported", rel, name, typ)
		}
	}
	responses := asMapValue(components["responses"])
	for name, raw := range responses {
		response := asMapValue(raw)
		if response == nil {
			c.rulef("http-shared", "%s: components.responses.%s must be an object", rel, name)
			continue
		}
		if _, ref := response["$ref"]; ref {
			continue
		}
		if v, _ := response["description"].(string); strings.TrimSpace(v) == "" {
			c.rulef("http-shared", "%s: components.responses.%s.description required", rel, name)
		}
		for header, rawHeader := range asMapValue(response["headers"]) {
			switch value := rawHeader.(type) {
			case string:
				if strings.TrimSpace(value) == "" {
					c.rulef("http-shared", "%s: components.responses.%s.headers.%s must not be empty", rel, name, header)
				}
			case map[string]any:
				if _, isRef := value["$ref"]; isRef {
					continue
				}
				if value["schema"] == nil {
					c.rulef("http-shared", "%s: components.responses.%s.headers.%s.schema required", rel, name, header)
				}
			default:
				c.rulef("http-shared", "%s: components.responses.%s.headers.%s must be a name or object", rel, name, header)
			}
		}
		for contentType, rawMedia := range asMapValue(response["content"]) {
			media := asMapValue(rawMedia)
			if media == nil || media["schema"] == nil {
				c.rulef("http-shared", "%s: components.responses.%s.content.%s.schema required", rel, name, contentType)
			}
		}
	}
	for name, raw := range asMapValue(components["parameters"]) {
		parameter := asMapValue(raw)
		if parameter == nil {
			c.rulef("http-shared", "%s: components.parameters.%s must be an object", rel, name)
			continue
		}
		if _, ref := parameter["$ref"]; ref {
			continue
		}
		if v, _ := parameter["name"].(string); strings.TrimSpace(v) == "" {
			c.rulef("http-shared", "%s: components.parameters.%s.name required", rel, name)
		}
		in, _ := parameter["in"].(string)
		if in != "path" && in != "query" && in != "header" {
			c.rulef("http-shared", "%s: components.parameters.%s.in must be path/query/header", rel, name)
		}
		if parameter["schema"] == nil {
			c.rulef("http-shared", "%s: components.parameters.%s.schema required", rel, name)
		}
		if in == "path" {
			if required, _ := parameter["required"].(bool); !required {
				c.rulef("http-shared", "%s: components.parameters.%s.required must be true for path", rel, name)
			}
		}
	}
	for name, raw := range asMapValue(components["headers"]) {
		header := asMapValue(raw)
		if header == nil {
			c.rulef("http-shared", "%s: components.headers.%s must be an object", rel, name)
			continue
		}
		if _, ref := header["$ref"]; ref {
			continue
		}
		if header["schema"] == nil {
			c.rulef("http-shared", "%s: components.headers.%s.schema required", rel, name)
		}
	}
	for name, raw := range asMapValue(components["schemas"]) {
		schema := asMapValue(raw)
		if schema == nil {
			c.rulef("http-shared", "%s: components.schemas.%s must be an object", rel, name)
			continue
		}
		if _, ref := schema["$ref"]; ref {
			continue
		}
		if isPlatform {
			if typ, _ := schema["type"].(string); typ != "object" {
				c.rulef("http-shared", "%s: components.schemas.%s must be type object", rel, name)
			}
			c.checkClosedObjects(schema, rel, "components.schemas."+name)
			continue
		}
		source := asMapValue(schema["source"])
		if source == nil {
			c.rulef("http-shared", "%s: components.schemas.%s.source required", rel, name)
			continue
		}
		count := 0
		for key, value := range source {
			switch key {
			case "service_type", "enum", "entity":
				if v, _ := value.(string); strings.TrimSpace(v) == "" {
					c.rulef("http-shared", "%s: components.schemas.%s.source.%s must not be empty", rel, name, key)
				}
				count++
			case "platform":
				if v, _ := value.(bool); !v {
					c.rulef("http-shared", "%s: components.schemas.%s.source.platform must be true", rel, name)
				}
				count++
			default:
				c.rulef("http-shared", "%s: components.schemas.%s.source.%s is not a source key", rel, name, key)
			}
		}
		if count != 1 {
			c.rulef("http-shared", "%s: components.schemas.%s.source must declare exactly one source key", rel, name)
		}
		if schema["properties"] != nil {
			if platform, _ := source["platform"].(bool); !platform {
				c.rulef("http-shared", "%s: components.schemas.%s.properties only allowed for platform schemas", rel, name)
			}
		}
	}
	for name, raw := range asMapValue(components["examples"]) {
		example := asMapValue(raw)
		if example == nil {
			c.rulef("http-shared", "%s: components.examples.%s must be an object", rel, name)
			continue
		}
		if _, ref := example["$ref"]; ref {
			continue
		}
		_, hasValue := example["value"]
		_, hasExternal := example["externalValue"]
		if hasValue == hasExternal {
			c.rulef("http-shared", "%s: components.examples.%s must declare exactly one of value/externalValue", rel, name)
		}
	}
	for name, raw := range asMapValue(components["requestBodies"]) {
		body := asMapValue(raw)
		if body == nil {
			c.rulef("http-shared", "%s: components.requestBodies.%s must be an object", rel, name)
			continue
		}
		if _, ref := body["$ref"]; ref {
			continue
		}
		content := asMapValue(body["content"])
		if len(content) == 0 {
			c.rulef("http-shared", "%s: components.requestBodies.%s.content required", rel, name)
		}
		for contentType, rawMedia := range content {
			media := asMapValue(rawMedia)
			if media == nil || media["schema"] == nil {
				c.rulef("http-shared", "%s: components.requestBodies.%s.content.%s.schema required", rel, name, contentType)
			}
		}
		if v, ok := body["required"]; ok {
			if _, ok := v.(bool); !ok {
				c.rulef("http-shared", "%s: components.requestBodies.%s.required must be a boolean", rel, name)
			}
		}
	}
	for name, raw := range asMapValue(components["links"]) {
		link := asMapValue(raw)
		if link == nil {
			c.rulef("http-shared", "%s: components.links.%s must be an object", rel, name)
			continue
		}
		if _, ref := link["$ref"]; ref {
			continue
		}
		opRef, _ := link["operationRef"].(string)
		opID, _ := link["operationId"].(string)
		if (opRef == "") == (opID == "") {
			c.rulef("http-shared", "%s: components.links.%s must declare exactly one of operationRef/operationId", rel, name)
		}
	}
	for name, raw := range asMapValue(components["callbacks"]) {
		callback := asMapValue(raw)
		if callback == nil {
			c.rulef("http-shared", "%s: components.callbacks.%s must be an object", rel, name)
			continue
		}
		if _, ref := callback["$ref"]; ref {
			continue
		}
		if len(callback) == 0 {
			c.rulef("http-shared", "%s: components.callbacks.%s must not be empty", rel, name)
		}
		for expr, rawItem := range callback {
			item := asMapValue(rawItem)
			if item == nil {
				c.rulef("http-shared", "%s: components.callbacks.%s.%s must be an object", rel, name, expr)
				continue
			}
			if !hasOperation(item) {
				c.rulef("http-shared", "%s: components.callbacks.%s.%s must contain an operation or $ref", rel, name, expr)
			}
		}
	}
	for name, raw := range asMapValue(components["pathItems"]) {
		item := asMapValue(raw)
		if item == nil {
			c.rulef("http-shared", "%s: components.pathItems.%s must be an object", rel, name)
			continue
		}
		if !hasOperation(item) {
			c.rulef("http-shared", "%s: components.pathItems.%s must contain an operation or $ref", rel, name)
		}
	}
	if isPlatform {
		for section, raw := range components {
			c.checkComponentRefs(rel, "components."+section, raw, names)
		}
	}
}

// hasOperation 判断 Path Item 是否声明了至少一个 HTTP operation 或 $ref。
func hasOperation(item map[string]any) bool {
	if _, ok := item["$ref"]; ok {
		return true
	}
	for _, method := range []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"} {
		if _, ok := item[method]; ok {
			return true
		}
	}
	return false
}

// isDataNode 判断字段值是否为任意 JSON 数据，其中的 $ref 只是数据而非引用。
func isDataNode(key string, child any) bool {
	if strings.HasPrefix(key, "x-") {
		return true
	}
	switch key {
	case "value", "example", "default", "enum", "const":
		return true
	case "examples":
		_, list := child.([]any)
		return list
	}
	return false
}

// checkComponentRefs 递归校验平台组件内的本地 $ref 目标存在。
func (c *Checker) checkComponentRefs(rel, where string, v any, names map[string]map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		if ref, _ := x["$ref"].(string); strings.HasPrefix(ref, "#/components/") {
			parts := strings.SplitN(strings.TrimPrefix(ref, "#/components/"), "/", 2)
			if len(parts) != 2 || names[parts[0]] == nil || !names[parts[0]][parts[1]] {
				c.rulef("http-shared", "%s: %s $ref %s does not resolve", rel, where, ref)
			}
		}
		for key, child := range x {
			if key == "$ref" || isDataNode(key, child) {
				continue
			}
			c.checkComponentRefs(rel, where+"."+key, child, names)
		}
	case []any:
		for i, child := range x {
			c.checkComponentRefs(rel, fmt.Sprintf("%s[%d]", where, i), child, names)
		}
	}
}

func (c *Checker) checkHTTPBindings(schema *Schema, serviceMeta map[string]serviceMeta, typeNames map[string]bool, jobServices map[string]bool) {
	httpFiles := glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob))
	httpSchemas := map[string]bool{}
	httpHeaders := map[string]bool{}
	httpParameters := map[string]bool{}
	httpParameterDefs := map[string]map[string]any{}
	httpSecuritySchemes := map[string]bool{}
	httpResponses := map[string]bool{}
	httpResponseDefs := map[string]map[string]any{}
	if c.httpOps == nil {
		c.httpOps = map[string]httpOpInfo{}
	}
	if c.httpFiles == nil {
		c.httpFiles = map[string]bool{}
	}
	policy, policyErr := c.loadHTTPPolicy()
	if policyErr != nil && c.strictHTTP {
		c.rulef("schema.load", "contracts/platform/protocol/http/*.yaml: %v", policyErr)
	}
	if policyErr == nil {
		c.checkHTTPBodyTypes(schema, policy.BodyTypes)
		c.authInjectedParams = map[string]bool{}
		for _, name := range policy.Middleware.Auth.InjectedParams {
			c.authInjectedParams[name] = true
		}
	}
	platformComponents := asMapValue(policy.Components)
	if platformComponents != nil {
		c.checkHTTPComponents(platformComponents, "contracts/platform/protocol/http/openapi.yaml", true)
		for name := range asMapValue(platformComponents["schemas"]) {
			httpSchemas[name] = true
		}
		for name := range asMapValue(platformComponents["headers"]) {
			httpHeaders[name] = true
		}
		for name, raw := range asMapValue(platformComponents["parameters"]) {
			httpParameters[name] = true
			if def, ok := asMap(raw); ok {
				httpParameterDefs[name] = def
			}
		}
		for name := range asMapValue(platformComponents["securitySchemes"]) {
			httpSecuritySchemes[name] = true
		}
		for name, raw := range asMapValue(platformComponents["responses"]) {
			httpResponses[name] = true
			if def, ok := asMap(raw); ok {
				httpResponseDefs[name] = def
			}
		}
	}
	clients := c.validClients()
	apiApps := c.loadAPIApps()
	flowConsumers := c.flowStepConsumers()
	ownerClientByFile := map[string]string{}
	seenRoutes := map[string]bool{}
	declaredHTTP := map[string]bool{}
	for _, file := range httpFiles {
		doc, err := loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", relPath(c.root, file), err)
			continue
		}
		rel := relPath(c.root, file)
		if c.strictHTTP {
			applyHTTPRequiredDefaults(doc)
			c.validateDoc(doc, schema.Fields, rel)
			c.checkHTTPHeaderKinds(rel, doc)
			c.checkFieldOrder(rel, schema.Fields, orderRules{})
		}
		contractid.NormalizeHTTPDoc(doc)
		fileOwnerClient, _ := doc["owner_client"].(string)
		c.checkHTTPPaths(rel, doc, clients)
		c.checkTargetFileName(schema, filepath.Base(rel), rel)
		c.checkStability(doc, rel)
		if want := schema.Targets.FileID(filepath.Base(rel)); doc["id"] != want {
			c.rulef("http-file", "%s: id %q must be %q", rel, doc["id"], want)
		}
		fileStability, _ := doc["stability"].(string)
		rawOps := rawHTTPOps(doc, policy, fileStability, c.httpAuthRequired(doc))
		rawByID := map[string]rawHTTPOperation{}
		for _, op := range rawOps {
			rawByID[op.ID] = op
		}
		if err := openapispec.NormalizeHTTPDocument(doc, c.httpTypeResolver, c.strictHTTP, openapispec.HTTPNormalizeOptions{TransportHeaders: policy.TransportHeaders, BodyTypes: policy.BodyTypes, ResponseNames: policy.ResponseNames(), Version: c.httpRouteVersion, AuthRequired: c.httpAuthRequired(doc)}); err != nil {
			if strings.Contains(err.Error(), "transport-managed") {
				c.rulef("http-source-headers", "%s: %v", rel, err)
			} else {
				c.rulef("http-shape", "%s: %v", rel, err)
			}
			// 归一化失败仍登记原始 operation 元数据，避免下游把“文件格式错误”
			// 误报成“service 未暴露 / used_by 漏项 / operation 不存在”的级联错误。
			fileID, _ := doc["id"].(string)
			if fileID != "" {
				c.httpFiles[fileID] = true
				declaredHTTP[fileID] = true
				ownerClientByFile[fileID] = fileOwnerClient
			}
			for _, op := range rawOps {
				c.markSeenRoute(seenRoutes, op.Client, op.Version, op.Business, op.Method)
				c.httpOps[op.ID] = httpOpInfo{FileID: fileID, Path: op.Path, Method: op.Method, Service: op.Service, Statuses: op.Statuses, Query: op.Query, RequiredQuery: op.RequiredQuery, ResponseTypes: op.ResponseTypes, OwnerClient: fileOwnerClient}
				c.addServiceUsedBy(op.Service, op.ID)
			}
			continue
		}
		fileID, _ := doc["id"].(string)
		if fileID != "" {
			c.httpFiles[fileID] = true
			declaredHTTP[fileID] = true
		}
		if fileID != "" {
			ownerClientByFile[fileID] = fileOwnerClient
		}
		// 归一化会为直接类型引用补出 components.schemas，这里校验的是生成后的组件。
		components, _ := asMap(doc["components"])
		headers, _ := asMap(components["headers"])
		for name := range headers {
			httpHeaders[name] = true
		}
		parameters, _ := asMap(components["parameters"])
		for name, raw := range parameters {
			httpParameters[name] = true
			if def, ok := asMap(raw); ok {
				httpParameterDefs[name] = def
			}
		}
		securitySchemes, _ := asMap(components["securitySchemes"])
		for name := range securitySchemes {
			httpSecuritySchemes[name] = true
		}
		responses, _ := asMap(components["responses"])
		for name, raw := range responses {
			httpResponses[name] = true
			if def, ok := asMap(raw); ok {
				httpResponseDefs[name] = def
			}
		}
		schemas, _ := asMap(components["schemas"])
		for name, raw := range schemas {
			httpSchemas[name] = true
			s, _ := asMap(raw)
			platform, _ := s["x-platform"].(bool)
			sources := 0
			if ref, _ := s["x-service-type"].(string); ref != "" {
				sources++
				if !match(`^cap\.services\.[a-z][a-z0-9_]*\.schemas\.[A-Za-z][A-Za-z0-9]*$`, ref) {
					c.rulef("http-components", "%s: components.schemas.%s.source.service_type must match cap.services.<file>.schemas.<Type>", rel, name)
				} else if typ, ok := contractid.ServiceSchemaID(ref); !ok || !typeNames[typ] {
					c.rulef("http-components", "%s: components.schemas.%s.source.service_type references unknown %s", rel, name, ref)
				}
			}
			if ref, _ := s["x-enum"].(string); ref != "" {
				sources++
				if !match(`^data\.enums\.[a-z][a-z0-9_]*\.enums\.[a-z][a-z0-9_]*$`, ref) {
					c.rulef("http-components", "%s: components.schemas.%s.source.enum must match data.enums.<name>", rel, name)
				} else if !c.enumDeclared(ref) {
					c.rulef("http-components", "%s: components.schemas.%s.source.enum references unknown enum %s", rel, name, ref)
				}
			}
			if ref, _ := s["x-entity"].(string); ref != "" {
				sources++
				if !match(`^data\.entities\.[a-z][a-z0-9_]*$`, ref) {
					c.rulef("http-components", "%s: components.schemas.%s.source.entity must match data.entities.<name>", rel, name)
				} else if _, ok := c.entities[ref]; !ok {
					c.rulef("http-components", "%s: components.schemas.%s.source.entity references unknown entity %s", rel, name, ref)
				}
			}
			switch {
			case platform && sources > 0:
				c.rulef("http-components", "%s: components.schemas.%s cannot combine source.platform with a type source", rel, name)
			case !platform && sources == 0:
				c.rulef("http-components", "%s: components.schemas.%s must declare exactly one of source.service_type/source.enum/source.entity/source.platform", rel, name)
			case !platform && sources > 1:
				c.rulef("http-components", "%s: components.schemas.%s declares more than one type source", rel, name)
			}
			if !platform {
				if _, ok := s["properties"]; ok {
					c.rulef("http-components", "%s: components.schemas.%s must not define properties; the type source is the single truth", rel, name)
				}
			} else if ap, ok := s["additionalProperties"].(bool); !ok || ap {
				c.rulef("http-components", "%s: components.schemas.%s platform schema must set additionalProperties:false", rel, name)
			}
			c.checkClosedObjects(s, rel, "components.schemas."+name)
		}
	}
	for _, file := range httpFiles {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		rel := relPath(c.root, file)
		collectRefs(doc, func(ref string) {
			switch {
			case strings.HasPrefix(ref, "#/components/schemas/"):
				if name := strings.TrimPrefix(ref, "#/components/schemas/"); !httpSchemas[name] {
					c.rulef("http-components", "%s: unknown schema $ref %s", rel, ref)
				}
			case strings.HasPrefix(ref, "#/components/headers/"):
				if name := strings.TrimPrefix(ref, "#/components/headers/"); !httpHeaders[name] {
					c.rulef("http-components", "%s: unknown header $ref %s", rel, ref)
				}
			case strings.HasPrefix(ref, "#/components/parameters/"):
				if name := strings.TrimPrefix(ref, "#/components/parameters/"); !httpParameters[name] {
					c.rulef("http-components", "%s: unknown parameter $ref %s", rel, ref)
				}
			case strings.HasPrefix(ref, "#/components/responses/"):
				if name := strings.TrimPrefix(ref, "#/components/responses/"); !httpResponses[name] {
					c.rulef("http-components", "%s: unknown response $ref %s", rel, ref)
				}
			default:
				c.rulef("http-components", "%s: unsupported $ref %s; use #/components/{schemas,headers,parameters,responses}/<Name>", rel, ref)
			}
		})
	}
	if c.strictHTTP {
		if !httpHeaders["RetryAfter"] {
			c.rulef("http-retry-after", "components.headers.RetryAfter is required for 429/503 responses")
		}
		for _, status := range append(append(append(append([]int{}, policy.Always...), policy.Secured...), policy.Body...), policy.Deprecated...) {
			name, ok := policy.ResponseName(status)
			if !ok {
				c.rulef("http-response-components", "platform baseline status %d has no shared response mapping", status)
				continue
			}
			if !httpResponses[name] {
				c.rulef("http-response-components", "platform baseline status %d requires components.responses.%s", status, name)
			}
		}
		for _, status := range []int{429, 503} {
			name, _ := policy.ResponseName(status)
			def, ok := httpResponseDefs[name]
			if ok && !retryAfterHeader(def) {
				c.rulef("http-retry-after", "components.responses.%s must declare Retry-After", name)
			}
		}
	}
	operationIDs := map[string]string{}
	operations := map[string]string{}
	serviceOps := map[string][]string{}
	for _, file := range httpFiles {
		doc, err := loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", relPath(c.root, file), err)
			continue
		}
		rel := relPath(c.root, file)
		contractid.NormalizeHTTPDoc(doc)
		opMeta := openapispec.CollectHTTPOperationMeta(doc)
		mount := openapispec.CollectHTTPMount(doc)
		ownerClient, _ := doc["owner_client"].(string)
		fileOwnerClient := ownerClient
		fileModule, _ := doc["owner_module"].(string)
		referencedServices := map[string]bool{}
		fileStability, _ := doc["stability"].(string)
		rawOps := rawHTTPOps(doc, policy, fileStability, c.httpAuthRequired(doc))
		rawByID := map[string]rawHTTPOperation{}
		subModules := map[string]bool{}
		for _, op := range rawOps {
			rawByID[op.ID] = op
			subModules[strings.SplitN(op.Business, "/", 2)[0]] = true
		}
		if err := openapispec.NormalizeHTTPDocument(doc, c.httpTypeResolver, c.strictHTTP, openapispec.HTTPNormalizeOptions{TransportHeaders: policy.TransportHeaders, BodyTypes: policy.BodyTypes, ResponseNames: policy.ResponseNames(), Version: c.httpRouteVersion, AuthRequired: c.httpAuthRequired(doc)}); err != nil {
			for _, op := range rawOps {
				if op.Service == "" {
					continue
				}
				c.markSeenRoute(seenRoutes, op.Client, op.Version, op.Business, op.Method)
				if _, ok := serviceMeta[op.Service]; !ok {
					continue
				}
				if jobServices[op.Service] {
					continue
				}
				serviceOps[op.Service] = append(serviceOps[op.Service], op.Method+" "+op.Path)
			}
			continue
		}
		fileID, _ := doc["id"].(string)
		components, _ := asMap(doc["components"])
		schemas, _ := asMap(components["schemas"])
		paths, _ := asMap(doc["paths"])
		for path, raw := range paths {
			p, _ := asMap(raw)
			for method, opRaw := range p {
				op, ok := asMap(opRaw)
				if !ok {
					continue
				}
				c.checkHTTPPathParams(rel, method, path, op)
				for i, rawParam := range asList(op["parameters"]) {
					param, _ := asMap(rawParam)
					if s, ok := asMap(param["schema"]); ok {
						c.checkClosedObjects(s, rel, fmt.Sprintf("%s %s parameters[%d]", method, path, i))
					}
				}
				for key := range op {
					if !strings.HasPrefix(key, "x-") || key == "x-flow" {
						continue
					}
					if !allowedOperationExtensions[key] {
						c.rulef("http-operation", "%s %s %s: unknown operation extension %s", rel, method, path, key)
					}
				}
				contractID, _ := op["x-contract-id"].(string)
				raw, hasRaw := rawByID[contractID]
				client, version := "", ""
				if hasRaw {
					client, version = raw.Client, raw.Version
				}
				opKey := client + "\x00" + version + "\x00" + path + "\x00" + method
				if prev, exists := operations[opKey]; exists {
					c.rulef("http-operation", "%s %s %s: duplicate operation (%s)", rel, method, path, prev)
				} else {
					operations[opKey] = rel
				}
				opID, _ := op["operationId"].(string)
				if prev, exists := operationIDs[opID]; exists {
					c.rulef("http-operation", "%s %s %s: duplicate operationId %s (also in %s)", rel, method, path, opID, prev)
				} else {
					operationIDs[opID] = rel
				}
				if timeout, ok := op["x-timeout-ms"]; ok {
					if n, ok := toInt(timeout); !ok || n <= 0 {
						c.rulef("http-operation", "%s %s %s: x-timeout-ms must be a positive integer", rel, method, path)
					}
				}
				meta := opMeta[contractID]
				responses, _ := asMap(op["responses"])
				c.checkHTTPStatusCodes(rel, method, path, responses, policy)
				serviceID, _ := op["x-service"].(string)
				if serviceID != "" {
					serviceOps[serviceID] = append(serviceOps[serviceID], method+" "+path)
				}
				if serviceID != "" {
					referencedServices[serviceID] = true
				}
				info := httpOpInfo{FileID: fileID, Path: path, Method: method, Service: serviceID, Statuses: map[int]bool{}, Codes: map[string]bool{}, UsedBy: append([]string{}, meta.UsedBy...), Query: map[string]bool{}, RequiredQuery: map[string]bool{}, ResponseTypes: map[int]string{}, OwnerClient: ownerClient, StatusErrors: map[int]map[string]bool{}}
				if hasRaw {
					if len(raw.ResponseTypes) > 0 {
						info.ResponseTypes = raw.ResponseTypes
					}
					for name := range raw.Query {
						info.Query[name] = true
					}
					for name := range raw.RequiredQuery {
						info.RequiredQuery[name] = true
					}
				}
				for _, rawParam := range asList(op["parameters"]) {
					param, _ := asMap(rawParam)
					if in, _ := param["in"].(string); in != "query" {
						continue
					}
					name, _ := param["name"].(string)
					if name == "" {
						continue
					}
					info.Query[name] = true
					if required, _ := param["required"].(bool); required {
						info.RequiredQuery[name] = true
					}
				}
				for status, rawResp := range responses {
					if n, err := strconv.Atoi(status); err == nil {
						info.Statuses[n] = true
						respMap, _ := asMap(rawResp)
						if info.StatusErrors[n] == nil {
							info.StatusErrors[n] = map[string]bool{}
						}
						for _, code := range asList(respMap["x-error-codes"]) {
							item, _ := asMap(code)
							if value, _ := item["error"].(string); value != "" {
								info.Codes[value] = true
								info.StatusErrors[n][value] = true
							}
						}
					}
				}
				for _, n := range policy.Always {
					info.Statuses[n] = true
				}
				if len(asList(op["security"])) > 0 {
					for _, n := range policy.Secured {
						info.Statuses[n] = true
					}
				}
				if op["requestBody"] != nil {
					for _, n := range policy.Body {
						info.Statuses[n] = true
					}
				}
				if fileStability == "deprecated" {
					for _, n := range policy.Deprecated {
						info.Statuses[n] = true
					}
				}
				if contractID != "" {
					c.httpOps[contractID] = info
				}
				for status, rawResp := range responses {
					resp, _ := asMap(rawResp)
					if content, ok := asMap(resp["content"]); ok {
						for _, rawMedia := range content {
							media, _ := asMap(rawMedia)
							mediaSchema, _ := asMap(media["schema"])
							c.checkClosedObjects(mediaSchema, rel, method+" "+path+" responses")
							if mediaSchema["x-service-return"] != nil {
								c.rulef("http-service-return", "%s %s %s: x-service-return removed; derive the type from the component", rel, method, path)
							}
						}
					}
					c.checkHTTPResponse(rel, method, path, status, resp, op, schemas, serviceMeta, policy.BodyTypes)
				}
				if op["x-flow"] != nil {
					c.rulef("http-operation", "%s %s %s: x-flow removed; use x-service", rel, method, path)
				}
				collectRefs(op, func(ref string) {
					if strings.HasPrefix(ref, "#/components/schemas/") {
						name := strings.TrimPrefix(ref, "#/components/schemas/")
						if !httpSchemas[name] {
							c.rulef("http-components", "%s %s %s: unknown schema $ref %s", rel, method, path, ref)
						}
					}
				})
				serviceRef, _ := op["x-service"].(string)
				if serviceRef == "" {
					c.rulef("http-operation", "%s %s %s: x-service required", rel, method, path)
					continue
				}
				c.addServiceUsedBy(serviceRef, contractID)
				target, ok := serviceMeta[serviceRef]
				if !ok {
					c.rulef("http-operation", "%s %s %s: unknown service %s", rel, method, path, serviceRef)
					continue
				}
				if target.module != fileModule {
					c.rulef("http-module", "%s %s %s: service %s belongs to %s, but the HTTP file belongs to %s", rel, method, path, serviceRef, target.module, fileModule)
				}
				if jobServices[serviceRef] {
					c.rulef("async-service", "%s %s %s: service %s is used by an async job and cannot be bound to http", rel, method, path, serviceRef)
					continue
				}
				if !servicePublic(target, "") {
					c.rulef("service-visibility", "%s %s %s: service %s is not public", rel, method, path, serviceRef)
				}
				sourceClient, sourceVersion, sourceBusiness := shortRouteClient(fileOwnerClient), c.httpRouteVersion, strings.TrimPrefix(path, "/")
				if hasRaw {
					sourceClient, sourceVersion, sourceBusiness = raw.Client, raw.Version, raw.Business
				}
				c.markSeenRoute(seenRoutes, sourceClient, sourceVersion, sourceBusiness, method)
				route, hasRoute := c.routePolicyForHTTP(sourceClient, sourceVersion, sourceBusiness, method)
				if hasRoute {
					if c.serviceHasAuthInjectedParam(target) && route.Auth != "Bearer" {
						c.rulef("http-route-access", "%s %s %s: service %s has auth-injected parameters and requires auth: Bearer", rel, method, path, serviceRef)
					}
				}
				if c.strictHTTP {
					c.checkHTTPConsumer(rel, method, path, contractID, meta.UsedBy, flowConsumers[contractID])
				}
				c.checkHTTPErrors(rel, method, path, op, target, responses, policy, fileStability == "deprecated")
				c.checkHTTPOperationSecurity(rel, method, path, op, httpSecuritySchemes, route)
				c.checkHTTPRouteShape(rel, method, path, op, policy)
				c.checkHTTPHeaders(rel, method, path, op, policy, fileStability == "deprecated")
				c.checkHTTPRequest(rel, method, path, op, target, schemas, httpParameters, httpParameterDefs, policy.BodyTypes)
				c.checkHTTPPagination(rel, method, path, op, target, schemas)
			}
		}
		if c.strictHTTP {
			c.checkHTTPMountServices(rel, mount, fileModule, serviceMeta, referencedServices)
			c.checkHTTPMountSubModules(rel, mount, fileModule, subModules)
		}
	}
	if c.strictHTTP {
		includedHTTP := map[string]bool{}
		for appName, app := range apiApps {
			for include := range app.Includes {
				includedHTTP[include] = true
				owner := ownerClientByFile[include]
				if owner == "" {
					continue
				}
				if owner != app.Client {
					c.rulef("http-client", "project.yaml: app %s (client %s) includes %s owned by %s", appName, app.Client, include, owner)
				}
			}
		}
		for id := range declaredHTTP {
			if !includedHTTP[id] {
				c.rulef("http-app-included", "contracts/project.yaml: %s is not included by any api app", id)
			}
		}
		for service, ops := range serviceOps {
			if len(ops) > 1 {
				sort.Strings(ops)
				c.rulef("http-consumer", "service %s is bound by %d operations (%s); split the service or add explicit operation-level consumers", service, len(ops), strings.Join(ops, ", "))
			}
		}
		c.checkHTTPRouteCoverage(seenRoutes)
	}
}

type rawHTTPOperation struct {
	ID            string
	Client        string
	Version       string
	Business      string
	Service       string
	Method        string
	Path          string
	Statuses      map[int]bool
	Query         map[string]bool
	RequiredQuery map[string]bool
	ResponseTypes map[int]string
}

// rawHTTPOps 从源契约读取 operation 元数据；normalizer 失败时仍可用它登记
// service/operation 的存在性，避免后续检查产生级联误报。
func rawHTTPOps(doc map[string]any, policy httpPolicy, stability string, authRequired map[string]bool) []rawHTTPOperation {
	fileID, _ := doc["id"].(string)
	var out []rawHTTPOperation
	paths, _ := asMap(doc["paths"])
	contractid.ForEachHTTPOperation(paths, func(client, version, business, method string, op map[string]any) {
		service, _ := op["service"].(string)
		query := map[string]bool{}
		requiredQuery := map[string]bool{}
		if request, ok := asMap(op["request"]); ok {
			for _, rawQuery := range asList(request["query"]) {
				param, _ := asMap(rawQuery)
				name, _ := param["name"].(string)
				if name == "" {
					continue
				}
				query[name] = true
				if required, _ := param["required"].(bool); required {
					requiredQuery[name] = true
				}
			}
		}
		statuses := map[int]bool{}
		responseTypes := map[int]string{}
		for status, rawResponse := range asMapValue(op["response"]) {
			if n, err := strconv.Atoi(status); err == nil {
				statuses[n] = true
				response, _ := asMap(rawResponse)
				body, _ := asMap(response["body"])
				if bodyType, _ := body["type"].(string); bodyType != "" {
					responseTypes[n] = bodyType
				}
			}
		}
		for _, n := range policy.Always {
			statuses[n] = true
		}
		fullPath := "/" + business
		secured := len(asList(op["security"])) > 0
		if !secured && authRequired != nil {
			secured = authRequired[routeKey(fullPath, method)]
		}
		if secured {
			for _, n := range policy.Secured {
				statuses[n] = true
			}
		}
		if request, ok := asMap(op["request"]); ok && request["body"] != nil {
			for _, n := range policy.Body {
				statuses[n] = true
			}
		}
		if stability == "deprecated" {
			for _, n := range policy.Deprecated {
				statuses[n] = true
			}
		}
		out = append(out, rawHTTPOperation{
			ID:            contractid.HTTPOperationID(fileID, client, version, business, method),
			Client:        client,
			Version:       version,
			Business:      business,
			Service:       service,
			Method:        method,
			Path:          fullPath,
			Statuses:      statuses,
			Query:         query,
			RequiredQuery: requiredQuery,
			ResponseTypes: responseTypes,
		})
	})
	return out
}

// applyHTTPRequiredDefaults 把省略的 required 按 true 补进内存文档。
// HTTP 语义默认必填；模板把该字段声明为 optional + default:true，源契约无需重复写 required: true。
func applyHTTPRequiredDefaults(doc map[string]any) {
	paths, _ := asMap(doc["paths"])
	contractid.ForEachHTTPOperation(paths, func(client, version, business, method string, op map[string]any) {
		request, _ := asMap(op["request"])
		applyRequiredDefaults(request["headers"])
		applyRequiredDefaults(request["query"])
		if body, ok := asMap(request["body"]); ok {
			setRequiredDefault(body)
			applyRequiredDefaults(body["fields"])
		}
		responses, _ := asMap(op["response"])
		for _, rawResp := range responses {
			resp, _ := asMap(rawResp)
			applyRequiredDefaults(resp["headers"])
		}
	})
}

func applyRequiredDefaults(raw any) {
	for _, item := range asList(raw) {
		if value, ok := asMap(item); ok {
			setRequiredDefault(value)
		}
	}
}

func setRequiredDefault(value map[string]any) {
	if _, ok := value["required"]; !ok {
		value["required"] = true
	}
}

// checkHTTPBodyTypes 校验模板里的 body.kind 枚举与平台的 body_types 映射不漂移。
func (c *Checker) checkHTTPBodyTypes(schema *Schema, bodyTypes map[string]string) {
	request, response := httpBodyKindEnums(schema)
	platform := make([]string, 0, len(bodyTypes))
	for kind := range bodyTypes {
		platform = append(platform, kind)
	}
	sort.Strings(platform)
	if !sameStringSet(request, platform) {
		sort.Strings(request)
		c.rulef("http-body-types", "request.body.kind enum %v must equal platform.http.wire.body_types keys %v", request, platform)
	}
	for _, kind := range response {
		if _, ok := bodyTypes[kind]; !ok {
			c.rulef("http-body-types", "response.body.kind %s is not declared in platform.http.wire.body_types", kind)
		}
	}
	if len(response) == 0 {
		c.rulef("http-body-types", "response.body.kind enum must not be empty")
	}
}

// httpBodyKindEnums 读取 _meta 中 request/response body.kind 的 enum。
func httpBodyKindEnums(schema *Schema) (request, response []string) {
	paths, ok := contractspec.FindField(schema.Fields, "paths")
	if !ok || len(paths.ItemFields) == 0 {
		return nil, nil
	}
	op := paths.ItemFields[0].Fields
	kindEnum := func(body Field) []string {
		kind, ok := contractspec.FindField(body.Fields, "kind")
		if !ok {
			return nil
		}
		out := make([]string, 0, len(kind.Enum))
		for _, value := range kind.Enum {
			if s, ok := value.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	if requestField, ok := contractspec.FindField(op, "request"); ok {
		if body, ok := contractspec.FindField(requestField.Fields, "body"); ok {
			request = kindEnum(body)
		}
	}
	if responseField, ok := contractspec.FindField(op, "response"); ok {
		if body, ok := contractspec.FindField(responseField.ItemFields, "body"); ok {
			response = kindEnum(body)
		}
	}
	return request, response
}

func (c *Checker) checkHTTPStatusCodes(rel, method, path string, responses map[string]any, policy httpPolicy) {
	if len(policy.SuccessCodes) == 0 && len(policy.ClientErrorCodes) == 0 && len(policy.ServerErrorCodes) == 0 {
		return
	}
	for status := range responses {
		code, err := strconv.Atoi(status)
		if err != nil {
			continue
		}
		var allowed []int
		switch {
		case code >= 200 && code < 300:
			allowed = policy.SuccessCodes
		case code >= 400 && code < 500:
			allowed = policy.ClientErrorCodes
		case code >= 500 && code < 600:
			allowed = policy.ServerErrorCodes
		}
		if allowed == nil || !containsInt(allowed, code) {
			c.rulef("http-status", "%s %s %s: status %d is not declared in platform.http.wire.status_codes", rel, method, path, code)
		}
	}
}

// checkClosedObjects 递归校验 schema 中的 object 均关闭额外字段。
func (c *Checker) checkClosedObjects(v any, rel, where string) {
	m, ok := asMap(v)
	if !ok {
		return
	}
	typ, _ := m["type"].(string)
	if typ == "object" || (typ == "" && m["properties"] != nil) {
		if ap, ok := m["additionalProperties"]; !ok || ap != false {
			c.rulef("http-components", "%s: %s must set additionalProperties: false", rel, where)
		}
	}
	if props, ok := asMap(m["properties"]); ok {
		for name, raw := range props {
			c.checkClosedObjects(raw, rel, where+"."+name)
		}
	}
	if items, ok := asMap(m["items"]); ok {
		c.checkClosedObjects(items, rel, where+".items")
	}
	if ap, ok := asMap(m["additionalProperties"]); ok {
		c.checkClosedObjects(ap, rel, where+".additionalProperties")
	}
	for _, key := range []string{"allOf", "oneOf", "anyOf", "prefixItems"} {
		for i, raw := range asList(m[key]) {
			c.checkClosedObjects(raw, rel, fmt.Sprintf("%s.%s[%d]", where, key, i))
		}
	}
}

func retryAfterHeader(resp map[string]any) bool {
	headers, _ := asMap(resp["headers"])
	ra, _ := asMap(headers["Retry-After"])
	if ra == nil {
		return false
	}
	if ref, _ := ra["$ref"].(string); ref != "" {
		return ref == "#/components/headers/RetryAfter"
	}
	_, ok := asMap(ra["schema"])
	return ok
}

// singleMediaSchema 返回唯一的媒体类型及其 schema；body 只允许一个媒体类型。
func singleMediaSchema(content map[string]any) (string, map[string]any) {
	if len(content) != 1 {
		return "", nil
	}
	for mediaType, raw := range content {
		media, _ := asMap(raw)
		schema, _ := asMap(media["schema"])
		return mediaType, schema
	}
	return "", nil
}

// bodyKindByMediaType 按 platform.http.wire.body_types 反查 body.kind。
func bodyKindByMediaType(bodyTypes map[string]string, mediaType string) string {
	for kind, value := range bodyTypes {
		if value == mediaType {
			return kind
		}
	}
	return ""
}

func schemaPropertyMap(v any) map[string]any {
	if m, ok := asMap(v); ok {
		return m
	}
	out := map[string]any{}
	for _, raw := range asList(v) {
		item, _ := asMap(raw)
		name, _ := item["id"].(string)
		if name == "" {
			continue
		}
		if schema, ok := asMap(item["schema"]); ok {
			out[name] = schema
		}
	}
	return out
}

// httpComponentSource 返回 component 的溯源种类与类型 ID。
func httpComponentSource(comp map[string]any) (string, string) {
	if comp == nil {
		return "", ""
	}
	if v, _ := comp["x-service-type"].(string); v != "" {
		return "service", v
	}
	if v, _ := comp["x-enum"].(string); v != "" {
		return "enum", v
	}
	if v, _ := comp["x-entity"].(string); v != "" {
		return "entity", v
	}
	if v, _ := comp["x-platform"].(bool); v {
		return "platform", ""
	}
	return "", ""
}

// checkHTTPOperationSecurity 校验 operation 的 security 与 cap.http_route 策略一致。
func (c *Checker) checkHTTPOperationSecurity(rel, method, path string, op map[string]any, schemes map[string]bool, route httpRoutePolicy) {
	securityDeclared := false
	if raw, ok := op["security"]; ok {
		for _, item := range asList(raw) {
			requirement, _ := asMap(item)
			if len(requirement) > 0 {
				securityDeclared = true
			}
			for name, scopes := range requirement {
				if !schemes[name] {
					c.rulef("http-security", "%s %s %s: unknown security scheme %s", rel, method, path, name)
				}
				if len(asList(scopes)) > 0 {
					c.rulef("http-security", "%s %s %s: security scheme %s scopes must be empty", rel, method, path, name)
				}
			}
		}
	}
	switch {
	case route.Auth == "Bearer" && !securityDeclared:
		c.rulef("http-security", "%s %s %s: route requires auth: Bearer but operation has no Bearer security", rel, method, path)
	case route.Auth != "" && route.Auth != "Bearer" && securityDeclared:
		c.rulef("http-security", "%s %s %s: route auth=%q but operation declares Bearer security", rel, method, path, route.Auth)
	case len(route.Permissions) > 0 && !securityDeclared:
		c.rulef("http-security", "%s %s %s: route permissions require Bearer security", rel, method, path)
	}
}

// checkHTTPResponse 校验 2xx 响应体与 service 业务返回值的一一对应。
func (c *Checker) checkHTTPResponse(rel, method, path, status string, resp map[string]any, op map[string]any, schemas map[string]any, serviceMeta map[string]serviceMeta, bodyTypes map[string]string) {
	code, err := strconv.Atoi(status)
	if err != nil || code < 200 || code >= 300 {
		return
	}
	serviceRef, _ := op["x-service"].(string)
	target, ok := serviceMeta[serviceRef]
	if !ok {
		return
	}
	content, _ := asMap(resp["content"])
	mediaType, schema := singleMediaSchema(content)
	if code == 204 {
		if len(target.returns) != 0 {
			c.rulef("http-service-return", "%s %s %s: 204 requires service %s without business returns", rel, method, path, serviceRef)
		}
		if mediaType != "" || schema != nil {
			c.rulef("http-service-return", "%s %s %s: 204 must not declare a response body", rel, method, path)
		}
		return
	}
	if schema == nil {
		c.rulef("http-service-return", "%s %s %s: %s requires a response body", rel, method, path, status)
		return
	}
	kind := bodyKindByMediaType(bodyTypes, mediaType)
	switch kind {
	case "json":
		ref, _ := schema["$ref"].(string)
		if !strings.HasPrefix(ref, "#/components/schemas/") {
			c.rulef("http-service-return", "%s %s %s: %s response schema must be a $ref to components.schemas", rel, method, path, status)
			return
		}
		name := strings.TrimPrefix(ref, "#/components/schemas/")
		comp, ok := asMap(schemas[name])
		if !ok {
			c.rulef("http-components", "%s %s %s: %s response $ref %s points to a missing component", rel, method, path, status, name)
			return
		}
		sourceKind, typeID := httpComponentSource(comp)
		if sourceKind == "" || sourceKind == "platform" {
			c.rulef("http-service-return", "%s %s %s: %s response component %s must be source.service_type/source.enum/source.entity", rel, method, path, status, name)
			return
		}
		found := false
		for _, rt := range target.returns {
			if rt.typ == typeID {
				found = true
				break
			}
		}
		if !found {
			c.rulef("http-service-return", "%s %s %s: %s response type %s is not a return of %s", rel, method, path, status, typeID, serviceRef)
		}
	case "text", "binary":
		family := c.httpSchemaFamily(schema, schemas)
		if family != "string" {
			c.rulef("http-service-return", "%s %s %s: %s %s response must be a string, got %s", rel, method, path, status, kind, family)
			return
		}
		found := false
		for _, rt := range target.returns {
			if familiesCompatible(family, c.httpServiceFamily(rt.typ)) {
				found = true
				break
			}
		}
		if !found {
			c.rulef("http-service-return", "%s %s %s: %s %s response is not a return of %s", rel, method, path, status, kind, serviceRef)
		}
	default:
		if mediaType == "" {
			c.rulef("http-service-return", "%s %s %s: %s response content type is missing", rel, method, path, status)
		} else {
			c.rulef("http-service-return", "%s %s %s: %s response media type %s is not declared in platform.body_types", rel, method, path, status, mediaType)
		}
	}
}

// errorCodeName 取错误码短名；错误码必须是全限定 platform.errors.<module>.<CODE>。
func errorCodeName(ref string) string {
	if _, code, ok := contractid.SplitError(ref); ok {
		return code
	}
	return ref
}

// checkHTTPErrors 校验 response.<status>.errors 与 service 错误闭包精确一致。
// errors[].error 只能是 wire；errors[].maps_from 只能承载 internal，并精确覆盖闭包里的 internal。
func (c *Checker) checkHTTPErrors(rel, method, path string, op map[string]any, target serviceMeta, responses map[string]any, policy httpPolicy, deprecated bool) {
	if c.internalWireTarget == nil {
		c.internalWireTarget = map[string]string{}
	}
	if c.platformInternalTarget == nil {
		c.platformInternalTarget = map[string]string{}
	}
	gotWire := map[string]bool{}
	gotInternal := map[string]string{}
	mappingTargets := map[string]bool{}
	for status, rawResp := range responses {
		resp, _ := asMap(rawResp)
		code, err := strconv.Atoi(status)
		if err != nil {
			continue
		}
		codes, has := resp["x-error-codes"]
		if code >= 200 && code < 300 {
			if has {
				c.rulef("http-errors", "%s %s %s: 2xx response %s must not declare errors", rel, method, path, status)
			}
			continue
		}
		if !has {
			continue
		}
		for _, raw := range asList(codes) {
			item, ok := asMap(raw)
			if !ok {
				c.rulef("http-errors", "%s %s %s: response %s errors must be {error, maps_from} objects", rel, method, path, status)
				continue
			}
			codeID, _ := item["error"].(string)
			if codeID == "" {
				c.rulef("http-errors", "%s %s %s: response %s error item requires error", rel, method, path, status)
				continue
			}
			short := errorCodeName(codeID)
			if !c.wireErrSet[codeID] {
				if c.errorIsInternalFull(codeID) {
					c.rulef("error-kind", "%s %s %s: internal error %s must be converted through maps_from", rel, method, path, codeID)
				} else {
					c.rulef("http-errors", "%s %s %s: unknown error %s", rel, method, path, codeID)
				}
				continue
			}
			if gotWire[codeID] {
				c.rulef("http-errors", "%s %s %s: duplicate error %s", rel, method, path, codeID)
				continue
			}
			gotWire[codeID] = true
			if want := c.errorStatus[short]; want == 0 {
				c.rulef("http-errors", "%s %s %s: error %s has no error_codes mapping", rel, method, path, codeID)
			} else if want != code {
				c.rulef("http-errors", "%s %s %s: %s has status %d but is listed under response %s", rel, method, path, codeID, want, status)
			}
			mapsFrom, hasMapsFrom := item["maps_from"]
			if !hasMapsFrom {
				c.rulef("http-errors", "%s %s %s: response %s error %s requires maps_from", rel, method, path, status, codeID)
				continue
			}
			if strings.HasPrefix(short, "COMMON_") && len(asList(mapsFrom)) == 0 {
				c.rulef("http-errors", "%s %s %s: %s is a platform error; do not list COMMON_*", rel, method, path, codeID)
				continue
			}
			for _, rawInternal := range asList(mapsFrom) {
				internalID, _ := rawInternal.(string)
				if internalID == "" {
					c.rulef("http-errors", "%s %s %s: response %s error %s maps_from must be non-empty platform.errors.* IDs", rel, method, path, status, codeID)
					continue
				}
				if !c.errorIsInternalFull(internalID) {
					if c.wireErrSet[internalID] {
						c.rulef("http-errors", "%s %s %s: response %s maps_from %s must be kind=internal", rel, method, path, status, internalID)
					} else {
						c.rulef("http-errors", "%s %s %s: response %s maps_from references unknown error %s", rel, method, path, status, internalID)
					}
					continue
				}
				if !target.errors[internalID] {
					c.rulef("http-errors", "%s %s %s: maps_from internal error %s is not declared by service %s", rel, method, path, internalID, op["x-service"])
				}
				if platformWire, ok := c.platformInternalTarget[internalID]; ok {
					c.rulef("http-errors", "%s %s %s: internal error %s is already mapped by platform wire_mappings to %s", rel, method, path, internalID, platformWire)
					continue
				}
				if prev, ok := gotInternal[internalID]; ok {
					c.rulef("http-errors", "%s %s %s: internal error %s is mapped to both %s and %s", rel, method, path, internalID, prev, codeID)
					continue
				}
				gotInternal[internalID] = codeID
				mappingTargets[codeID] = true
				if prev, ok := c.internalWireTarget[internalID]; ok && prev != codeID {
					c.rulef("http-errors", "%s %s %s: internal error %s is already mapped to %s", rel, method, path, internalID, prev)
				} else if !ok {
					c.internalWireTarget[internalID] = codeID
				}
			}
			if !target.errors[codeID] && !strings.HasPrefix(short, "COMMON_") && len(asList(mapsFrom)) == 0 {
				c.rulef("http-errors", "%s %s %s: %s is not declared by service %s", rel, method, path, codeID, op["x-service"])
			}
		}
	}
	secured := len(asList(op["security"])) > 0
	for code := range target.errors {
		if c.errorIsInternalFull(code) {
			if _, mapped := gotInternal[code]; !mapped {
				if _, platformMapped := c.platformInternalTarget[code]; !platformMapped {
					c.rulef("http-errors", "%s %s %s: internal error %s from service %s has no maps_from conversion", rel, method, path, code, op["x-service"])
				}
			}
			continue
		}
		short := errorCodeName(code)
		status := c.errorStatus[short]
		if status == 0 {
			c.rulef("http-errors", "%s %s %s: service error %s has no error_codes mapping", rel, method, path, code)
			continue
		}
		hasBody := op["requestBody"] != nil
		covered := containsInt(policy.Always, status) ||
			(secured && containsInt(policy.Secured, status)) ||
			(hasBody && containsInt(policy.Body, status)) ||
			(deprecated && containsInt(policy.Deprecated, status))
		if !covered {
			if _, ok := responses[fmt.Sprint(status)]; !ok {
				c.rulef("http-errors", "%s %s %s: service error %s status %d has no response (baseline or errors)", rel, method, path, code, status)
			}
		}
	}
	want := map[string]bool{}
	for code := range target.errors {
		if c.errorIsInternalFull(code) {
			continue
		}
		short := errorCodeName(code)
		if !strings.HasPrefix(short, "COMMON_") {
			want[code] = true
		}
	}
	for code := range want {
		if !gotWire[code] {
			c.rulef("http-errors", "%s %s %s: missing error %s from responses.<status>.errors", rel, method, path, code)
		}
	}
	for code := range gotWire {
		short := errorCodeName(code)
		if !want[code] && !strings.HasPrefix(short, "COMMON_") && !mappingTargets[code] {
			c.rulef("http-errors", "%s %s %s: unexpected error %s in responses", rel, method, path, code)
		}
	}
}

// checkHTTPConsumer 校验 operation 的 flow step 消费者与 step.protocol 双向引用。
func (c *Checker) checkHTTPConsumer(rel, method, path, contractID string, usedBy []string, expected map[string]bool) {
	declared := map[string]bool{}
	for _, step := range usedBy {
		if declared[step] {
			c.rulef("http-consumer", "%s %s %s: duplicate used_by %s", rel, method, path, step)
			continue
		}
		declared[step] = true
		if !expected[step] {
			c.rulef("http-consumer", "%s %s %s: used_by %s does not declare protocol %s", rel, method, path, step, contractID)
		}
	}
	for step := range expected {
		if !declared[step] {
			c.rulef("http-consumer", "%s %s %s: missing used_by %s", rel, method, path, step)
		}
	}
}

// flowStepConsumers 返回 operation ID → 声明 step.protocol 的 flow step 集合。
func (c *Checker) flowStepConsumers() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	schema, err := c.loadSchemaByType("feature.flows")
	if err != nil {
		return out
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID, _ := doc["id"].(string)
		if fileID == "" {
			continue
		}
		for _, rawOp := range asList(doc["operations"]) {
			op, _ := asMap(rawOp)
			opID, _ := op["id"].(string)
			if opID == "" {
				continue
			}
			for _, rawStep := range asList(op["steps"]) {
				step, _ := asMap(rawStep)
				protocol, _ := step["protocol"].(string)
				stepID, _ := step["id"].(string)
				if protocol == "" || stepID == "" {
					continue
				}
				if out[protocol] == nil {
					out[protocol] = map[string]bool{}
				}
				out[protocol][fileID+".operations."+opID+".steps."+stepID] = true
			}
		}
	}
	return out
}

// checkHTTPPaths 校验 paths 的 client/version/业务路径/ method 层级。
func (c *Checker) checkHTTPPaths(rel string, doc map[string]any, clients map[string]bool) {
	owner, _ := doc["owner_client"].(string)
	owner = shortRouteClient(owner)
	paths, _ := asMap(doc["paths"])
	if len(paths) == 0 {
		c.rulef("http-shape", "%s: paths must declare at least one client", rel)
		return
	}
	if len(paths) != 1 {
		c.rulef("http-client", "%s: paths must declare exactly one client, got %d", rel, len(paths))
	}
	current, supported := c.loadHTTPVersionSet()
	for client, rawVersions := range paths {
		if !clients[client] {
			c.rulef("http-client", "%s: unknown client %s", rel, client)
		}
		if client != owner {
			c.rulef("http-client", "%s: paths client %s must equal owner_client %s", rel, client, owner)
		}
		versions, _ := asMap(rawVersions)
		if len(versions) == 0 {
			c.rulef("http-shape", "%s: client %s must declare at least one version", rel, client)
			continue
		}
		if current != "" && versions[current] == nil {
			c.rulef("http-version", "%s: client %s is missing current version %s", rel, client, current)
		}
		for version, rawBusinesses := range versions {
			if !match(`^v[0-9]+$`, version) {
				c.rulef("http-version", "%s: client %s has invalid version key %q; expected v<number>", rel, client, version)
				continue
			}
			if len(supported) > 0 && !supported[version] {
				c.rulef("http-version", "%s: version %s is not in platform.http.versioning.api.supported", rel, version)
			}
			businesses, _ := asMap(rawBusinesses)
			if len(businesses) == 0 {
				c.rulef("http-shape", "%s: %s/%s must declare at least one business path", rel, client, version)
				continue
			}
			for business, rawMethods := range businesses {
				if business == "" || strings.HasPrefix(business, "/") || !match(`^[A-Za-z0-9_{}-]+(/[A-Za-z0-9_{}-]+)*$`, business) {
					c.rulef("http-shape", "%s: %s/%s has invalid business path key %q; must not start with /", rel, client, version, business)
					continue
				}
				methods, _ := asMap(rawMethods)
				if len(methods) == 0 {
					c.rulef("http-shape", "%s: %s/%s/%s must declare at least one method", rel, client, version, business)
				}
				for method := range methods {
					switch method {
					case "get", "post", "put", "patch", "delete":
					default:
						c.rulef("http-shape", "%s: %s/%s/%s has invalid method %q", rel, client, version, business, method)
					}
				}
			}
		}
	}
}

// loadHTTPVersionSet 读取 platform.http.versioning 的 current 与 supported。
func (c *Checker) loadHTTPVersionSet() (string, map[string]bool) {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/protocol/http/versioning.yaml"))
	if err != nil {
		return "", nil
	}
	api, _ := asMap(doc["api"])
	current, _ := api["current"].(string)
	supported := map[string]bool{}
	for _, raw := range asList(api["supported"]) {
		if version, _ := raw.(string); version != "" {
			supported[version] = true
		}
	}
	return current, supported
}

// checkHTTPMountSubModules 校验 mount.sub_modules 与 paths 业务路径首段双向一致，
// 且每个子模块都是 owner_module 下已登记的 cap.services。
func (c *Checker) checkHTTPMountSubModules(rel string, mount openapispec.HTTPMount, module string, computed map[string]bool) {
	declared := map[string]bool{}
	for _, sub := range mount.SubModules {
		if declared[sub] {
			c.rulef("http-mount", "%s: mount.sub_modules repeats %s", rel, sub)
			continue
		}
		declared[sub] = true
		owner, ok := c.serviceOwner["cap.services."+sub]
		if !ok {
			if len(c.serviceOwner) > 0 {
				c.rulef("http-mount", "%s: mount.sub_modules references unknown service set cap.services.%s", rel, sub)
			}
			continue
		}
		if module != "" && owner != module {
			c.rulef("http-mount", "%s: mount.sub_modules %s belongs to %s, but the HTTP file belongs to %s", rel, sub, owner, module)
		}
	}
	for sub := range computed {
		if !declared[sub] {
			c.rulef("http-mount", "%s: mount.sub_modules is missing %s", rel, sub)
		}
	}
	for sub := range declared {
		if !computed[sub] {
			c.rulef("http-mount", "%s: mount.sub_modules contains unused sub-module %s", rel, sub)
		}
	}
}

// checkHTTPMountServices 校验 mount.services 与 paths 引用集合双向一致，且 service 同模块。
func (c *Checker) checkHTTPMountServices(rel string, mount openapispec.HTTPMount, module string, services map[string]serviceMeta, referenced map[string]bool) {
	declared := map[string]bool{}
	for _, ref := range mount.Services {
		if declared[ref] {
			c.rulef("http-mount", "%s: mount.services repeats %s", rel, ref)
			continue
		}
		declared[ref] = true
		target, ok := services[ref]
		if !ok {
			if len(services) > 0 {
				c.rulef("http-mount", "%s: mount.services references unknown service %s", rel, ref)
			}
			continue
		}
		if target.module != "" && module != "" && target.module != module {
			c.rulef("http-module", "%s: mount.services %s belongs to %s, but the HTTP file belongs to %s", rel, ref, services[ref].module, module)
		}
	}
	for ref := range referenced {
		if !declared[ref] {
			c.rulef("http-mount", "%s: mount.services is missing %s", rel, ref)
		}
	}
	for ref := range declared {
		if !referenced[ref] {
			c.rulef("http-mount", "%s: mount.services contains unused service %s", rel, ref)
		}
	}
}

// checkHTTPPathParams 校验路径占位符与 request.path 声明一一对应。
func (c *Checker) checkHTTPPathParams(rel, method, path string, op map[string]any) {
	placeholders := map[string]bool{}
	for i := 0; i < len(path); i++ {
		if path[i] != '{' {
			continue
		}
		end := strings.IndexByte(path[i:], '}')
		if end < 0 {
			c.rulef("http-path-params", "%s %s %s: unclosed path placeholder", rel, method, path)
			return
		}
		name := path[i+1 : i+end]
		if !match(`^[a-z][a-z0-9_]*$`, name) {
			c.rulef("http-path-params", "%s %s %s: path placeholder {%s} must match [a-z][a-z0-9_]*", rel, method, path, name)
		}
		placeholders[name] = true
		i += end
	}
	declared := map[string]bool{}
	for _, raw := range asList(op["parameters"]) {
		param, _ := asMap(raw)
		if in, _ := param["in"].(string); in != "path" {
			continue
		}
		name, _ := param["name"].(string)
		declared[name] = true
		if required, ok := param["required"].(bool); !ok || !required {
			c.rulef("http-path-params", "%s %s %s: path parameter %s must be required", rel, method, path, name)
		}
	}
	for name := range declared {
		if !placeholders[name] {
			c.rulef("http-path-params", "%s %s %s: path parameter %s is not present in the path template", rel, method, path, name)
		}
	}
	for name := range placeholders {
		if !declared[name] {
			c.rulef("http-path-params", "%s %s %s: path placeholder {%s} has no request.path declaration", rel, method, path, name)
		}
	}
}

// checkHTTPHeaderKinds 校验源契约 header 恰好声明 auth/value/type 之一。
// 归一化后的形式无法再区分三者来源，因此必须在契约层拦截。
func (c *Checker) checkHTTPHeaderKinds(rel string, doc map[string]any) {
	paths, _ := asMap(doc["paths"])
	contractid.ForEachHTTPOperation(paths, func(client, version, business, method string, op map[string]any) {
		where := fmt.Sprintf("%s %s %s/%s/%s", rel, strings.ToUpper(method), client, version, business)
		request, _ := asMap(op["request"])
		for i, raw := range asList(request["headers"]) {
			c.checkHTTPHeaderKind(where+" request.headers", i, raw, true)
		}
		responses, _ := asMap(op["response"])
		for status, rawResp := range responses {
			resp, _ := asMap(rawResp)
			for i, raw := range asList(resp["headers"]) {
				c.checkHTTPHeaderKind(fmt.Sprintf("%s response.%s.headers", where, status), i, raw, false)
			}
		}
	})
}

func (c *Checker) checkHTTPHeaderKind(where string, index int, raw any, request bool) {
	header, _ := asMap(raw)
	if header == nil {
		return
	}
	name, _ := header["name"].(string)
	if request && strings.EqualFold(name, "Authorization") {
		c.rulef("http-source-headers", "%s[%d]: Authorization must be declared via cap.http_route.auth, not in the protocol source", where, index)
	}
	kinds := 0
	if value, ok := header["value"]; ok {
		kinds++
		if s, _ := value.(string); strings.TrimSpace(s) == "" {
			c.rulef("http-source-headers", "%s[%d] (%s): value must not be empty", where, index, name)
		}
	}
	if _, ok := header["type"]; ok {
		kinds++
	}
	if kinds != 1 {
		c.rulef("http-source-headers", "%s[%d] (%s): header must declare exactly one of value/type", where, index, name)
	}
}

// checkHTTPHeaders 校验归一化后的 header 参数与响应头没有重复或误写。
func (c *Checker) checkHTTPHeaders(rel, method, path string, op map[string]any, policy openapispec.HTTPPolicy, deprecated bool) {
	requestHeaders := headerNameSet(policy.Headers.Request)
	responseHeaders := headerNameSet(policy.Headers.Response)
	seen := map[string]bool{}
	for _, raw := range asList(op["parameters"]) {
		param, _ := asMap(raw)
		if param == nil {
			continue
		}
		if in, _ := param["in"].(string); in != "header" {
			continue
		}
		name, _ := param["name"].(string)
		if name == "" {
			c.rulef("http-headers", "%s %s %s: header parameter name required", rel, method, path)
			continue
		}
		if seen[strings.ToLower(name)] {
			c.rulef("http-headers", "%s %s %s: duplicate header %s", rel, method, path, name)
		}
		seen[strings.ToLower(name)] = true
		if strings.EqualFold(name, "Content-Type") || strings.EqualFold(name, "Authorization") {
			c.rulef("http-headers", "%s %s %s: %s must be represented as body media type or security, not a header parameter", rel, method, path, name)
			continue
		}
		if strings.EqualFold(name, "X-Request-Id") {
			c.rulef("http-headers", "%s %s %s: %s is server-generated and must not be a header parameter", rel, method, path, name)
			continue
		}
		if !requestHeaders[strings.ToLower(name)] {
			c.rulef("http-headers", "%s %s %s: request header %s is not registered in platform.http.headers.request", rel, method, path, name)
		}
	}
	responses, _ := asMap(op["responses"])
	for status, raw := range responses {
		resp, _ := asMap(raw)
		if resp == nil {
			continue
		}
		for name := range asMapValue(resp["headers"]) {
			lower := strings.ToLower(name)
			if lower == "content-type" {
				c.rulef("http-headers", "%s %s %s: response %s Content-Type must be represented as body media type", rel, method, path, status)
				continue
			}
			if !responseHeaders[lower] {
				c.rulef("http-headers", "%s %s %s: response header %s is not registered in platform.http.headers.response", rel, method, path, name)
			}
			switch lower {
			case "retry-after":
				if status != "429" && status != "503" {
					c.rulef("http-headers", "%s %s %s: Retry-After is only allowed on 429/503", rel, method, path)
				}
			case "location":
				if status != "201" {
					c.rulef("http-headers", "%s %s %s: Location is only allowed on 201", rel, method, path)
				}
			case "deprecation", "sunset":
				if !deprecated {
					c.rulef("http-headers", "%s %s %s: %s is only allowed on deprecated operations", rel, method, path, name)
				}
			}
		}
	}
}

// checkHTTPRequest 校验请求体与 HTTP 参数都来自 x-service 的 params，且覆盖全部必填参数。
func (c *Checker) checkHTTPRequest(rel, method, path string, op map[string]any, target serviceMeta, schemas map[string]any, httpParameters map[string]bool, httpParameterDefs map[string]map[string]any, bodyTypes map[string]string) {
	params, ok := asMap(op["x-service-params"])
	if !ok {
		c.rulef("http-service-params", "%s %s %s: x-service-params required", rel, method, path)
		return
	}
	for key := range params {
		switch key {
		case "body", "form", "path", "query":
		default:
			c.rulef("http-service-params", "%s %s %s: unknown x-service-params key %s", rel, method, path, key)
		}
	}
	bearerAuth := securityDeclares(op, "Bearer")
	rb, hasRB := asMap(op["requestBody"])
	if hasRB && (method == "get" || method == "head") {
		c.rulef("http-shape", "%s %s %s: GET/HEAD must not declare a request body", rel, method, path)
	}
	var bodySchema map[string]any
	bodyKind := ""
	if hasRB {
		content, _ := asMap(rb["content"])
		mediaType, schema := singleMediaSchema(content)
		bodySchema = schema
		bodyKind = bodyKindByMediaType(bodyTypes, mediaType)
		c.checkClosedObjects(bodySchema, rel, method+" "+path+" requestBody")
		family := c.httpSchemaFamily(bodySchema, schemas)
		switch bodyKind {
		case "json", "form", "multipart":
			if family != "object" && !strings.HasPrefix(family, "schema:") && !strings.HasPrefix(family, "entity:") {
				c.rulef("http-service-type", "%s %s %s: %s requestBody must be an object schema, got %s", rel, method, path, bodyKind, family)
			}
		case "text", "binary":
			if family != "string" {
				c.rulef("http-service-type", "%s %s %s: %s requestBody must be a string, got %s", rel, method, path, bodyKind, family)
			}
		default:
			if mediaType == "" {
				c.rulef("http-service-type", "%s %s %s: requestBody content type is missing", rel, method, path)
			} else {
				c.rulef("http-service-type", "%s %s %s: requestBody media type %s is not declared in platform.body_types", rel, method, path, mediaType)
			}
		}
	}
	body, hasBody := params["body"]
	form, hasForm := params["form"]
	if hasBody && hasForm {
		c.rulef("http-service-params", "%s %s %s: x-service-params.body and form are mutually exclusive", rel, method, path)
	}
	if hasBody && !hasRB {
		c.rulef("http-service-type", "%s %s %s: x-service-params.body declared but requestBody is missing", rel, method, path)
	}
	if hasForm && !hasRB {
		c.rulef("http-service-type", "%s %s %s: x-service-params.form declared but requestBody is missing", rel, method, path)
	}
	if !hasBody && !hasForm && hasRB {
		c.rulef("http-service-type", "%s %s %s: requestBody declared but x-service-params.body/form is missing", rel, method, path)
	}
	covered := map[string]bool{}
	if hasBody {
		paramPath, ok := serviceParamPath(body)
		if !ok {
			c.rulef("http-service-type", "%s %s %s: x-service-params.body must be params.<service parameter path>, got %v", rel, method, path, body)
		} else if hasRB {
			decl, exists := target.paramDecls[paramPath]
			if !exists || strings.Contains(paramPath, ".") {
				c.rulef("http-service-type", "%s %s %s: body maps to unknown service parameter %s", rel, method, path, paramPath)
			} else {
				if c.isAuthInjectedParam(paramPath) {
					c.rulef("http-service-params", "%s %s %s: body must not map to auth-injected service parameter %s", rel, method, path, paramPath)
				}
				covered[paramPath] = true
				if target.requiredParams[paramPath] {
					if required, _ := rb["required"].(bool); !required {
						c.rulef("http-service-params", "%s %s %s: requestBody must be required because service parameter %s is required", rel, method, path, paramPath)
					}
				}
				if bodyKind == "text" || bodyKind == "binary" {
					if !familiesCompatible(c.httpSchemaFamily(bodySchema, schemas), c.httpServiceFamily(decl)) {
						c.rulef("http-service-type", "%s %s %s: %s body type differs from service parameter %s (%s)", rel, method, path, bodyKind, paramPath, decl)
					}
				} else if bodyKind != "" {
					ref, _ := bodySchema["$ref"].(string)
					if !strings.HasPrefix(ref, "#/components/schemas/") {
						c.rulef("http-service-type", "%s %s %s: body for %s must be a $ref to its service schema", rel, method, path, paramPath)
					} else {
						name := strings.TrimPrefix(ref, "#/components/schemas/")
						comp, ok := asMap(schemas[name])
						if !ok {
							c.rulef("http-components", "%s %s %s: requestBody $ref %s points to a missing component", rel, method, path, name)
						} else if kind, typeID := httpComponentSource(comp); kind == "" || kind == "platform" {
							c.rulef("http-service-type", "%s %s %s: requestBody component %s must be source.service_type/source.enum/source.entity", rel, method, path, name)
						} else if typeID != decl {
							c.rulef("http-service-type", "%s %s %s: requestBody type %s is not the type of %s (%s)", rel, method, path, typeID, paramPath, decl)
						}
					}
				}
			}
		}
	}

	if hasForm {
		declared := map[string]map[string]bool{}
		for _, raw := range asList(form) {
			entry, _ := asMap(raw)
			from, _ := entry["from"].(string)
			to, _ := entry["to"].(string)
			if from == "" || to == "" {
				c.rulef("http-service-params", "%s %s %s: form field requires from/to", rel, method, path)
				continue
			}
			servicePath, ok := serviceParamPath(to)
			if !ok {
				c.rulef("http-service-params", "%s %s %s: form field %s must map to params.<service parameter path>, got %v", rel, method, path, from, to)
				continue
			}
			if c.isAuthInjectedParam(strings.Split(servicePath, ".")[0]) {
				c.rulef("http-service-params", "%s %s %s: form field %s must not map to auth-injected service parameter %s", rel, method, path, from, servicePath)
				continue
			}
			top := strings.Split(servicePath, ".")[0]
			field := strings.Split(strings.TrimPrefix(servicePath, top+"."), ".")[0]
			if field == "" {
				c.rulef("http-service-params", "%s %s %s: form field %s must map to params.%s.<field>", rel, method, path, from, top)
				continue
			}
			if declared[top] == nil {
				declared[top] = map[string]bool{}
			}
			declared[top][field] = true
			covered[top] = true
			decl, ok := c.serviceParamType(target, servicePath)
			if !ok {
				c.rulef("http-service-params", "%s %s %s: form field %s maps to unknown service field params.%s", rel, method, path, from, servicePath)
				continue
			}
			props := schemaPropertyMap(bodySchema["properties"])
			if prop, _ := asMap(props[from]); prop != nil {
				httpFamily := c.httpSchemaFamily(prop, schemas)
				if !familiesCompatible(httpFamily, c.httpServiceFamily(decl)) {
					c.rulef("http-service-params", "%s %s %s: form field %s type differs from service field params.%s (%s)", rel, method, path, from, servicePath, decl)
				} else if httpType, _ := entry["type"].(string); httpType != "" {
					if hb, sb, bad := c.httpIntegerBits(httpType, decl); bad {
						c.rulef("http-service-params", "%s %s %s: form field %s integer bits %d do not match service field params.%s (%s, bits %d)", rel, method, path, from, hb, servicePath, decl, sb)
					}
				}
			}
		}
		for top, fields := range declared {
			decl := target.paramDecls[top]
			def := target.typeSchemas[strings.TrimPrefix(decl, "*")]
			for _, rawProp := range asList(def["properties"]) {
				prop, _ := asMap(rawProp)
				name, _ := prop["id"].(string)
				required, _ := prop["required"].(bool)
				if required && !fields[name] {
					c.rulef("http-service-params", "%s %s %s: form field %s is required by service parameter params.%s", rel, method, path, name, top)
				}
			}
		}
	}

	httpParams := map[string]map[string]any{}
	for _, raw := range asList(op["parameters"]) {
		param, _ := asMap(raw)
		if param == nil {
			continue
		}
		if ref, _ := param["$ref"].(string); ref != "" {
			name := strings.TrimPrefix(ref, "#/components/parameters/")
			def, ok := httpParameterDefs[name]
			if !ok {
				c.rulef("http-service-params", "%s %s %s: unknown parameter $ref %s", rel, method, path, ref)
				continue
			}
			if !httpParameters[name] {
				c.rulef("http-service-params", "%s %s %s: parameter $ref %s is not declared in components.parameters", rel, method, path, ref)
			}
			param = def
		}
		in, _ := param["in"].(string)
		name, _ := param["name"].(string)
		if in == "path" || in == "query" {
			httpParams[in+"\x00"+name] = param
		}
	}
	mapped := map[string]bool{}
	for _, location := range []string{"path", "query"} {
		for _, raw := range asList(params[location]) {
			entry, _ := asMap(raw)
			from, _ := entry["from"].(string)
			to, _ := entry["to"].(string)
			if from == "" {
				c.rulef("http-service-params", "%s %s %s: %s to declaration required", rel, method, path, location)
				continue
			}
			param, ok := httpParams[location+"\x00"+from]
			if !ok {
				c.rulef("http-service-params", "%s %s %s: %s parameter %s is not declared in request.%s", rel, method, path, location, from, location)
				continue
			}
			mapped[location+"\x00"+from] = true
			servicePath, ok := serviceParamPath(to)
			if !ok {
				c.rulef("http-service-params", "%s %s %s: %s parameter %s to must map to params.<service parameter path>, got %v", rel, method, path, location, from, to)
				continue
			}
			if c.isAuthInjectedParam(strings.Split(servicePath, ".")[0]) {
				c.rulef("http-service-params", "%s %s %s: %s parameter %s must not map to auth-injected service parameter %s", rel, method, path, location, from, servicePath)
				continue
			}
			covered[strings.Split(servicePath, ".")[0]] = true
			decl, ok := c.serviceParamType(target, servicePath)
			if !ok {
				c.rulef("http-service-params", "%s %s %s: %s parameter %s maps to unknown service field params.%s", rel, method, path, location, from, servicePath)
				continue
			}
			schema, _ := asMap(param["schema"])
			if schema == nil {
				c.rulef("http-service-params", "%s %s %s: %s parameter %s requires a schema", rel, method, path, location, from)
				continue
			}
			httpFamily := c.httpSchemaFamily(schema, schemas)
			if strings.HasPrefix(httpFamily, "object") || strings.HasPrefix(httpFamily, "schema:") || strings.HasPrefix(httpFamily, "entity:") {
				c.rulef("http-service-params", "%s %s %s: %s parameter %s must be scalar or enum, got %s", rel, method, path, location, from, httpFamily)
				continue
			}
			if location == "path" && httpFamily == "array" {
				c.rulef("http-service-params", "%s %s %s: path parameter %s must be scalar or enum, got array", rel, method, path, from)
				continue
			}
			if !familiesCompatible(httpFamily, c.httpServiceFamily(decl)) {
				c.rulef("http-service-params", "%s %s %s: %s parameter %s type differs from service field params.%s (%s)", rel, method, path, location, from, servicePath, decl)
			} else if httpType, _ := entry["type"].(string); httpType != "" {
				if hb, sb, bad := c.httpIntegerBits(httpType, decl); bad {
					c.rulef("http-service-params", "%s %s %s: %s parameter %s integer bits %d do not match service field params.%s (%s, bits %d)", rel, method, path, location, from, hb, servicePath, decl, sb)
				}
			}
		}
	}
	for key := range httpParams {
		if !mapped[key] {
			c.rulef("http-service-params", "%s %s %s: HTTP parameter %s has no to declaration", rel, method, path, strings.ReplaceAll(key, "\x00", " "))
		}
	}
	for name := range target.requiredParams {
		if c.isAuthInjectedParam(name) {
			if !bearerAuth {
				c.rulef("http-service-params", "%s %s %s: auth-injected service parameter %s requires security.Bearer=true", rel, method, path, name)
			}
			continue
		}
		if !covered[name] {
			c.rulef("http-service-params", "%s %s %s: required service parameter %s is not covered", rel, method, path, name)
		}
	}
}

// isAuthInjectedParam 判断 service 参数是否由 Bearer 中间件注入，而不是来自 HTTP 参数。
func (c *Checker) isAuthInjectedParam(name string) bool {
	return c.authInjectedParams[name]
}

// securityDeclares 判断 operation.security 是否声明了某个 scheme。
func securityDeclares(op map[string]any, scheme string) bool {
	for _, item := range asList(op["security"]) {
		requirement, _ := asMap(item)
		if _, ok := requirement[scheme]; ok {
			return true
		}
	}
	return false
}

// serviceParamPath 解析 request 参数 to 的 params.<name>[.<field>] 表达式。
func serviceParamPath(raw any) (string, bool) {
	value, _ := raw.(string)
	path := strings.TrimPrefix(value, "params.")
	if path == value || path == "" {
		return "", false
	}
	if !match(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`, path) {
		return "", false
	}
	return path, true
}

// serviceParamType 解析 service 参数路径（param 或 param.field）的静态类型。
func (c *Checker) serviceParamType(target serviceMeta, path string) (string, bool) {
	parts := strings.Split(path, ".")
	base, ok := target.paramDecls[parts[0]]
	if !ok {
		return "", false
	}
	if len(parts) == 1 {
		return base, true
	}
	typ := strings.TrimPrefix(base, "*")
	def := target.typeSchemas[typ]
	if def == nil {
		return "", false
	}
	props := schemaPropertyMap(def["properties"])
	for i, part := range parts[1:] {
		node, ok := asMap(props[part])
		if !ok {
			return "", false
		}
		if i == len(parts[1:])-1 {
			if ref, _ := node["ref"].(string); ref != "" {
				return ref, true
			}
			if t, _ := node["type"].(string); t != "" {
				return t, true
			}
			return "", false
		}
		if t, _ := node["type"].(string); t == "_types.schemas.object" {
			props = schemaPropertyMap(node["properties"])
			continue
		}
		return "", false
	}
	return "", false
}

// httpIntegerBits 比较 HTTP 参数类型与 service 声明类型的 integer 位宽；非 integer 或无法解析时不返回 mismatch。
func (c *Checker) httpIntegerBits(httpType, serviceType string) (httpBits, serviceBits int, mismatch bool) {
	if c.httpServiceFamily(httpType) != "integer" || c.httpServiceFamily(serviceType) != "integer" {
		return 0, 0, false
	}
	httpBits, httpOK := c.typeIntegerBits(httpType)
	serviceBits, serviceOK := c.typeIntegerBits(serviceType)
	if !httpOK || !serviceOK {
		return 0, 0, false
	}
	return httpBits, serviceBits, httpBits != serviceBits
}

// httpServiceFamily 把契约类型归一为可比较的类型族。
func (c *Checker) httpServiceFamily(t string) string {
	t = strings.TrimPrefix(strings.TrimSpace(t), "*")
	if strings.HasPrefix(t, "_types.structures.list<") {
		return "array"
	}
	if class, name, ok := contractspec.SplitTypeRef(t); ok && class == contractspec.TypeClassCustom {
		if custom, ok := c.valueTypes.CustomTypes[name]; ok {
			family, variant, _ := custom.Basics()
			if family == "timestamp" && variant == "long" {
				return "integer"
			}
			return c.httpServiceFamily(family)
		}
	}
	if family, variant, ok := contractspec.SplitBasicsRef(t); ok {
		if family == "timestamp" && variant == "long" {
			return "integer"
		}
		t = family
	}
	if custom, ok := c.valueTypes.CustomTypes[t]; ok {
		family, variant, _ := custom.Basics()
		if family == "timestamp" && variant == "long" {
			return "integer"
		}
		return c.httpServiceFamily(family)
	}
	switch t {
	case "string", "timestamp", "datetime", "bytes", "bit", "xml":
		return "string"
	case "integer":
		return "integer"
	case "boolean":
		return "boolean"
	case "float", "decimal", "number":
		return "number"
	case "json":
		return "object"
	}
	switch {
	case strings.HasPrefix(t, "data.entities."):
		return "entity:" + t
	case strings.HasPrefix(t, "data.enums."):
		return "enum:" + t
	case strings.HasPrefix(t, "cap.services.") && strings.Contains(t, ".schemas."):
		return "schema:" + t
	}
	return "object"
}

// httpSchemaFamily 把 OpenAPI schema 归一为与 httpServiceFamily 可比较的类型族。
func (c *Checker) httpSchemaFamily(schema map[string]any, schemas map[string]any) string {
	if schema == nil {
		return "unknown"
	}
	if ref, _ := schema["$ref"].(string); ref != "" {
		name := strings.TrimPrefix(ref, "#/components/schemas/")
		comp, _ := asMap(schemas[name])
		switch kind, typeID := httpComponentSource(comp); kind {
		case "service":
			return "schema:" + typeID
		case "enum":
			return "enum:" + typeID
		case "entity":
			return "entity:" + typeID
		case "platform":
			return "object"
		}
		return "unknown"
	}
	switch t, _ := schema["type"].(string); t {
	case "string":
		return "string"
	case "integer":
		return "integer"
	case "boolean":
		return "boolean"
	case "number":
		return "number"
	case "array":
		return "array"
	case "object":
		return "object"
	}
	return "unknown"
}

func familiesCompatible(httpFamily, serviceFamily string) bool {
	if httpFamily == serviceFamily {
		return true
	}
	return httpFamily == "string" && strings.HasPrefix(serviceFamily, "enum:")
}
