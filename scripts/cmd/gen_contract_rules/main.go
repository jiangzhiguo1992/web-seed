// gen_contract_rules 从 contracts/_meta 模板提取跨领域复用的命名正则与枚举词表，
// 生成 Go 常量，避免校验器/生成器再手写一份规则导致双源漂移。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"go.yaml.in/yaml/v4"
)

type values struct {
	errorCodePattern     string
	mediaTypePattern     string
	toolVersionPattern   string
	versionNumberPattern string
	snakeNamePattern     string
	rbacActions          []string
	queryCRUDKinds       []string
	logFieldGroups       []string
}

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "fail if generated file is stale")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	v, err := collect(abs)
	if err != nil {
		fail(err)
	}
	content, err := render(v)
	if err != nil {
		fail(err)
	}
	out := filepath.Join(abs, "scripts", "cmd", "internal", "contractspec", "rule_consts_gen.go")
	if *check {
		existing, err := os.ReadFile(out)
		if err != nil {
			fail(err)
		}
		if !bytes.Equal(existing, content) {
			fail(fmt.Errorf("%s is stale; run make gen-contract-rules", out))
		}
		fmt.Println("contract-rules: OK")
		return
	}
	if err := os.WriteFile(out, content, 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("wrote %s\n", out)
}

func collect(root string) (values, error) {
	shared, err := contractspec.LoadSharedTypes(filepath.Join(root, "contracts", "_meta"))
	if err != nil {
		return values{}, err
	}
	objectKind, ok := shared.Schemas["object"]
	if !ok {
		return values{}, fmt.Errorf("_types.schemas.object missing")
	}
	properties, ok := contractspec.FindField(objectKind.Keys, "properties")
	if !ok {
		return values{}, fmt.Errorf("_types.schemas.object.keys.properties missing")
	}
	propertyName, ok := contractspec.FindField(properties.ItemFields, "id")
	if !ok || propertyName.Pattern == "" {
		return values{}, fmt.Errorf("_types.schemas.object.keys.properties.item_fields.id missing pattern")
	}

	response, err := loadSchema(root, "plug.protocol.http.response")
	if err != nil {
		return values{}, err
	}
	errorsField, ok := response.FieldAt("errors")
	if !ok || len(errorsField.KeyPatterns) != 1 {
		return values{}, fmt.Errorf("plug.protocol.http.response.errors must have exactly one key_patterns entry")
	}
	allSchemas, err := loadAllContractSchemas(root)
	if err != nil {
		return values{}, err
	}
	if err := checkErrorCodePatternFields(allSchemas, errorsField.KeyPatterns[0]); err != nil {
		return values{}, err
	}

	request, err := loadSchema(root, "plug.protocol.http.request")
	if err != nil {
		return values{}, err
	}
	mediaField, ok := request.FieldAt("header_values", "accepts", "value")
	if !ok || mediaField.Pattern == "" {
		return values{}, fmt.Errorf("plug.protocol.http.request.header_values.accepts.value missing pattern")
	}
	for _, candidate := range []struct {
		label  string
		fields []string
	}{
		{"plug.protocol.http.request.headers.enum", []string{"headers", "enum"}},
		{"plug.protocol.http.request.header_values.accepts.response_content_types", []string{"header_values", "accepts", "response_content_types"}},
		{"plug.protocol.http.request.header_values.content-types.value", []string{"header_values", "content-types", "value"}},
	} {
		field, ok := request.FieldAt(candidate.fields...)
		if !ok || field.Pattern != mediaField.Pattern {
			return values{}, fmt.Errorf("%s pattern must equal header_values.accepts.value pattern", candidate.label)
		}
	}
	responseHeaders, ok := response.FieldAt("headers", "enum")
	if !ok || responseHeaders.Pattern != mediaField.Pattern {
		return values{}, fmt.Errorf("plug.protocol.http.response.headers.enum pattern must equal request media type pattern")
	}

	versions, err := loadSchema(root, "plug.versions")
	if err != nil {
		return values{}, err
	}
	toolVersion, ok := versions.FieldAt("tools", "version")
	if !ok || toolVersion.Pattern == "" {
		return values{}, fmt.Errorf("plug.versions.tools.version missing pattern")
	}
	versionNumber, ok := versions.FieldAt("services", "version")
	if !ok || versionNumber.Pattern == "" {
		return values{}, fmt.Errorf("plug.versions.services.version missing pattern")
	}
	thirdPartyVersion, ok := versions.FieldAt("third_parties", "version")
	if !ok || thirdPartyVersion.Pattern != versionNumber.Pattern {
		return values{}, fmt.Errorf("plug.versions.third_parties.version pattern must equal services.version pattern")
	}

	rbac, err := loadSchema(root, "plug.rbac")
	if err != nil {
		return values{}, err
	}
	actionField, ok := rbac.FieldAt("permissions", "action")
	if !ok || len(actionField.Enum) == 0 {
		return values{}, fmt.Errorf("plug.rbac.permissions.action missing enum")
	}

	queries, err := loadSchema(root, "data.queries")
	if err != nil {
		return values{}, err
	}
	kindField, ok := queries.FieldAt("queries", "tables", "kind")
	if !ok || len(kindField.Enum) == 0 {
		return values{}, fmt.Errorf("data.queries.queries[].tables[].kind missing enum")
	}

	logs, err := loadSchema(root, "plug.logs")
	if err != nil {
		return values{}, err
	}
	logFields, ok := logs.FieldAt("fields")
	if !ok || len(logFields.Fields) == 0 {
		return values{}, fmt.Errorf("plug.logs.fields missing aspect groups")
	}
	var logGroups []string
	for _, field := range logFields.Fields {
		logGroups = append(logGroups, field.Name)
	}

	permissionRef, ok := rbac.FieldAt("requirements", "flows", "permissions")
	if !ok || permissionRef.Pattern == "" {
		return values{}, fmt.Errorf("plug.rbac.requirements.flows.permissions missing pattern")
	}
	i18nRef, ok := allSchemas["plug.errors"].FieldAt("errors", "i18n")
	if !ok || i18nRef.Pattern == "" {
		return values{}, fmt.Errorf("plug.errors.errors.i18n missing pattern")
	}
	queryRef, ok := allSchemas["data.entities"].FieldAt("model", "queries")
	if !ok || queryRef.Pattern == "" {
		return values{}, fmt.Errorf("data.entities.model.queries missing pattern")
	}
	entityID, ok := allSchemas["data.entities"].FieldAt("id")
	if !ok || entityID.Pattern == "" {
		return values{}, fmt.Errorf("data.entities.id missing pattern")
	}
	tableID, ok := allSchemas["data.tables"].FieldAt("id")
	if !ok || tableID.Pattern == "" {
		return values{}, fmt.Errorf("data.tables.id missing pattern")
	}
	serviceFileID, ok := allSchemas["biz.services"].FieldAt("id")
	if !ok || serviceFileID.Pattern == "" {
		return values{}, fmt.Errorf("biz.services.id missing pattern")
	}
	serviceItem, ok := allSchemas["biz.protocols.http"].FieldAt("paths", "get", "service")
	if !ok || serviceItem.Pattern == "" {
		return values{}, fmt.Errorf("biz.protocols.http.paths.get.service missing pattern")
	}
	serviceReturn, ok := allSchemas["biz.protocols.http"].FieldAt("paths", "get", "response", "data", "from")
	if !ok || serviceReturn.Pattern == "" {
		return values{}, fmt.Errorf("biz.protocols.http.paths.get.response.data.from missing pattern")
	}
	serviceStep, ok := rbac.FieldAt("requirements", "services", "service")
	if !ok || serviceStep.Pattern == "" {
		return values{}, fmt.Errorf("plug.rbac.requirements.services.service missing pattern")
	}
	serviceParam, ok := allSchemas["biz.protocols.http"].FieldAt("paths", "get", "request", "body", "to")
	if !ok || serviceParam.Pattern == "" {
		return values{}, fmt.Errorf("biz.protocols.http.paths.get.request.body.to missing pattern")
	}
	serviceRule, ok := allSchemas["biz.services"].FieldAt("services", "steps", "rules")
	if !ok || serviceRule.Pattern == "" {
		return values{}, fmt.Errorf("biz.services.services.steps.rules missing pattern")
	}
	flowID, ok := allSchemas["view.flows"].FieldAt("id")
	if !ok || flowID.Pattern == "" {
		return values{}, fmt.Errorf("view.flows.id missing pattern")
	}
	flowOperation, ok := allSchemas["view.flows"].FieldAt("info", "exports")
	if !ok || flowOperation.Pattern == "" {
		return values{}, fmt.Errorf("view.flows.info.exports missing pattern")
	}
	flowStep, ok := allSchemas["view.flows"].FieldAt("rules", "used_by")
	if !ok || flowStep.Pattern == "" {
		return values{}, fmt.Errorf("view.flows.rules.used_by missing pattern")
	}
	flowRule, ok := allSchemas["view.flows"].FieldAt("operations", "steps", "rules")
	if !ok || flowRule.Pattern == "" {
		return values{}, fmt.Errorf("view.flows.operations.steps.rules missing pattern")
	}
	pageID, ok := allSchemas["view.pages"].FieldAt("id")
	if !ok || pageID.Pattern == "" {
		return values{}, fmt.Errorf("view.pages.id missing pattern")
	}
	pageAction, ok := allSchemas["view.pages"].FieldAt("info", "exports")
	if !ok || pageAction.Pattern == "" {
		return values{}, fmt.Errorf("view.pages.info.exports missing pattern")
	}
	iframeID, ok := allSchemas["view.iframes"].FieldAt("id")
	if !ok || iframeID.Pattern == "" {
		return values{}, fmt.Errorf("view.iframes.id missing pattern")
	}
	iframeAction, ok := allSchemas["view.iframes"].FieldAt("info", "exports")
	if !ok || iframeAction.Pattern == "" {
		return values{}, fmt.Errorf("view.iframes.info.exports missing pattern")
	}
	popupID, ok := allSchemas["view.popups"].FieldAt("id")
	if !ok || popupID.Pattern == "" {
		return values{}, fmt.Errorf("view.popups.id missing pattern")
	}
	popupAction, ok := allSchemas["view.popups"].FieldAt("info", "exports")
	if !ok || popupAction.Pattern == "" {
		return values{}, fmt.Errorf("view.popups.info.exports missing pattern")
	}
	protocolFile, ok := allSchemas["plug.registry"].FieldAt("clients", "protocols")
	if !ok || protocolFile.Pattern == "" {
		return values{}, fmt.Errorf("plug.registry.clients.protocols missing pattern")
	}
	protocolAny, ok := allSchemas["view.flows"].FieldAt("info", "protocols")
	if !ok || protocolAny.Pattern == "" {
		return values{}, fmt.Errorf("view.flows.info.protocols missing pattern")
	}
	protocolPath, ok := allSchemas["plug.access"].FieldAt("limits", "protocols")
	if !ok || protocolPath.Pattern == "" {
		return values{}, fmt.Errorf("plug.access.limits.protocols missing pattern")
	}
	protocolHTTP, ok := rbac.FieldAt("requirements", "protocols", "protocol")
	if !ok || protocolHTTP.Pattern == "" {
		return values{}, fmt.Errorf("plug.rbac.requirements.protocols.protocol missing pattern")
	}
	protocolStep, ok := allSchemas["biz.services"].FieldAt("services", "steps", "protocol")
	if !ok || protocolStep.Pattern == "" {
		return values{}, fmt.Errorf("biz.services.services.steps.protocol missing pattern")
	}
	protocolExternalID, ok := allSchemas["biz.protocols.external"].FieldAt("id")
	if !ok || protocolExternalID.Pattern == "" {
		return values{}, fmt.Errorf("biz.protocols.external.id missing pattern")
	}
	protocolHTTPID, ok := allSchemas["biz.protocols.http"].FieldAt("id")
	if !ok || protocolHTTPID.Pattern == "" {
		return values{}, fmt.Errorf("biz.protocols.http.id missing pattern")
	}
	storageTable, ok := allSchemas["data.queries"].FieldAt("queries", "archive")
	if !ok || storageTable.Pattern == "" {
		return values{}, fmt.Errorf("data.queries.queries.archive missing pattern")
	}
	storageCache, ok := allSchemas["data.queries"].FieldAt("queries", "caches")
	if !ok || storageCache.Pattern == "" {
		return values{}, fmt.Errorf("data.queries.queries.caches missing pattern")
	}
	ownerModule, ok := allSchemas["biz.services"].FieldAt("owner_module")
	if !ok || ownerModule.Pattern == "" {
		return values{}, fmt.Errorf("biz.services.owner_module missing pattern")
	}
	ownerClient, ok := allSchemas["view.pages"].FieldAt("owner_client")
	if !ok || ownerClient.Pattern == "" {
		return values{}, fmt.Errorf("view.pages.owner_client missing pattern")
	}
	families := []referencePatternFamily{
		{name: "permission", marker: `plug\.rbac\.permissions\.`, canonical: permissionRef.Pattern},
		{name: "i18n", marker: `plug\.i18n\.`, canonical: i18nRef.Pattern, allowedPaths: map[string]bool{
			"plug.i18n.id":              true,
			"plug.i18n.formats.used_by": true,
		}},
		{name: "query", marker: `data\.queries\.`, canonical: queryRef.Pattern, allowedPaths: map[string]bool{
			"data.queries.id":                            true,
			"plug.registry.modules.queries":              true,
			"data.enums.enums.used_by":                   true,
			"biz.services.services.steps.errors.sources": true,
		}},
		{name: "entity", marker: `data\.entities\.`, canonical: entityID.Pattern, skipComposites: true, allowedPaths: map[string]bool{
			"biz.services.services.steps.validations": true,
			"view.flows.operations.steps.validations": true,
		}},
		{name: "table", marker: `data\.tables\.`, canonical: tableID.Pattern, skipComposites: true, allowedPaths: map[string]bool{
			"data.entities.fields.source.column":            true,
			"data.entities.fields.source.join.from":         true,
			"data.entities.fields.source.join.to":           true,
			"data.entities.fields.source.join.through.from": true,
			"data.entities.fields.source.join.through.to":   true,
			"data.queries.queries.returns.columns":          true,
			"data.storage.caches.key":                       true,
			"data.tables.table.references":                  true,
			"data.tables.table.referenced_by":               true,
			"data.tables.columns.redundancy.column":         true,
			"data.tables.columns.references.column":         true,
			"data.queries.queries.constraints":              true,
		}},
		{name: "service", marker: `biz\.services\.`, canonical: serviceFileID.Pattern, skipComposites: true, additionalCanonicals: []string{
			serviceItem.Pattern, serviceReturn.Pattern, serviceStep.Pattern, serviceParam.Pattern, serviceRule.Pattern,
		}},
		{name: "flow", marker: `view\.flows\.`, canonical: flowID.Pattern, skipComposites: true, additionalCanonicals: []string{
			flowOperation.Pattern, flowStep.Pattern, flowRule.Pattern,
		}},
		{name: "page", marker: `view\.pages\.`, canonical: pageID.Pattern, skipComposites: true, additionalCanonicals: []string{pageAction.Pattern}},
		{name: "iframe", marker: `view\.iframes\.`, canonical: iframeID.Pattern, skipComposites: true, additionalCanonicals: []string{iframeAction.Pattern}},
		{name: "popup", marker: `view\.popups\.`, canonical: popupID.Pattern, skipComposites: true, additionalCanonicals: []string{popupAction.Pattern}},
		{name: "protocol", marker: `biz\.protocols\.`, canonical: protocolFile.Pattern, skipComposites: true, additionalCanonicals: []string{
			protocolAny.Pattern, protocolPath.Pattern, protocolHTTP.Pattern, protocolStep.Pattern, protocolExternalID.Pattern, protocolHTTPID.Pattern,
		}},
		{name: "storage", marker: `data\.storage\.`, canonical: storageTable.Pattern, skipComposites: true, additionalCanonicals: []string{storageCache.Pattern}},
		{name: "registry-module", marker: `plug\.registry\.modules\.`, canonical: ownerModule.Pattern, skipComposites: true},
		{name: "registry-client", marker: `plug\.registry\.clients\.`, canonical: ownerClient.Pattern, skipComposites: true},
	}
	if err := checkReferencePatternFields(allSchemas, families); err != nil {
		return values{}, err
	}
	if err := validateReferenceFamilyEntries(allSchemas, families); err != nil {
		return values{}, err
	}

	return values{
		errorCodePattern:     errorsField.KeyPatterns[0],
		mediaTypePattern:     mediaField.Pattern,
		toolVersionPattern:   toolVersion.Pattern,
		versionNumberPattern: versionNumber.Pattern,
		snakeNamePattern:     propertyName.Pattern,
		rbacActions:          enumStrings(actionField.Enum),
		queryCRUDKinds:       enumStrings(kindField.Enum),
		logFieldGroups:       logGroups,
	}, nil
}

type referencePatternFamily struct {
	name                 string
	marker               string
	canonical            string
	additionalCanonicals []string
	skipComposites       bool
	allowedPaths         map[string]bool
}

// checkReferencePatternFields 对无法仅靠字段名枚举的引用族使用标记正则兜底：
// 新字段只要写了该引用族的前缀，就必须复用 canonical 模式或显式允许的变体模式。
func checkReferencePatternFields(schemas map[string]*contractspec.Schema, families []referencePatternFamily) error {
	var types []string
	for typ := range schemas {
		types = append(types, typ)
	}
	sort.Strings(types)
	for _, typ := range types {
		if err := checkReferencePatternFieldsIn(typ, schemas[typ].Fields, families); err != nil {
			return err
		}
	}
	return nil
}

func checkReferencePatternFieldsIn(prefix string, fields []contractspec.Field, families []referencePatternFamily) error {
	for _, field := range fields {
		path := prefix + "." + field.Name
		patterns := append([]string{field.Pattern}, field.KeyPatterns...)
		for _, pattern := range patterns {
			if pattern == "" {
				continue
			}
			for _, family := range families {
				if !referencePatternAllowed(family, path, pattern) {
					return fmt.Errorf("%s: %s reference pattern does not match canonical template pattern", path, family.name)
				}
			}
		}
		if err := checkReferencePatternFieldsIn(path, field.Fields, families); err != nil {
			return err
		}
		if err := checkReferencePatternFieldsIn(path, field.ItemFields, families); err != nil {
			return err
		}
	}
	return nil
}

func referencePatternAllowed(family referencePatternFamily, path, pattern string) bool {
	if !strings.Contains(pattern, family.marker) || referencePatternIsIntrinsic(family, pattern) {
		return true
	}
	return family.allowedPaths[path]
}

func referencePatternIsIntrinsic(family referencePatternFamily, pattern string) bool {
	if pattern == family.canonical || containsString(family.additionalCanonicals, pattern) {
		return true
	}
	return family.skipComposites && strings.Contains(pattern, "|")
}

// validateReferenceFamilyEntries 拒绝过期的例外清单：允许的字段路径必须仍存在且
// 仍携带该引用族前缀；additionalCanonicals 必须在当前模板中仍被至少一个字段使用。
func validateReferenceFamilyEntries(schemas map[string]*contractspec.Schema, families []referencePatternFamily) error {
	fields := map[string]contractspec.Field{}
	var types []string
	for typ := range schemas {
		types = append(types, typ)
	}
	sort.Strings(types)
	for _, typ := range types {
		collectSchemaFields(typ, schemas[typ].Fields, fields)
	}
	for _, family := range families {
		var paths []string
		for path := range family.allowedPaths {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			field, ok := fields[path]
			if !ok {
				return fmt.Errorf("%s: stale allowed path for %s reference family", path, family.name)
			}
			used := false
			for _, pattern := range fieldPatterns(field) {
				if strings.Contains(pattern, family.marker) && !referencePatternIsIntrinsic(family, pattern) {
					used = true
					break
				}
			}
			if !used {
				return fmt.Errorf("%s: allowed path no longer needs an exception for %s reference family", path, family.name)
			}
		}
		for _, canonical := range family.additionalCanonicals {
			used := false
			for _, field := range fields {
				if containsString(fieldPatterns(field), canonical) {
					used = true
					break
				}
			}
			if !used {
				return fmt.Errorf("%s: stale additional canonical for %s reference family", canonical, family.name)
			}
		}
	}
	return nil
}

func collectSchemaFields(prefix string, fields []contractspec.Field, out map[string]contractspec.Field) {
	for _, field := range fields {
		path := prefix + "." + field.Name
		out[path] = field
		collectSchemaFields(path, field.Fields, out)
		collectSchemaFields(path, field.ItemFields, out)
	}
}

func fieldPatterns(field contractspec.Field) []string {
	out := make([]string, 0, 1+len(field.KeyPatterns))
	if field.Pattern != "" {
		out = append(out, field.Pattern)
	}
	out = append(out, field.KeyPatterns...)
	return out
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func loadSchema(root, typ string) (*contractspec.Schema, error) {
	schema, _, err := contractspec.LoadSchemaByType(root, typ)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", typ, err)
	}
	return schema, nil
}

func loadAllContractSchemas(root string) (map[string]*contractspec.Schema, error) {
	files, err := filepath.Glob(filepath.Join(root, "contracts", "_meta", "*.yaml"))
	if err != nil {
		return nil, err
	}
	out := map[string]*contractspec.Schema{}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var head struct {
			ID string `yaml:"id"`
		}
		if err := yaml.Unmarshal(b, &head); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		typ, ok := strings.CutPrefix(head.ID, "meta.")
		if !ok || typ == "types" || typ == "styles" || typ == "widgets" {
			continue
		}
		schema, err := loadSchema(root, typ)
		if err != nil {
			return nil, err
		}
		out[typ] = schema
	}
	return out, nil
}

// checkErrorCodePatternFields 让所有语义为“错误码引用”的字段共用同一正则，
// 不只校验生成器取值的那一个字段，避免模板局部分叉后 checker 各自为政。
func checkErrorCodePatternFields(schemas map[string]*contractspec.Schema, canonical string) error {
	var types []string
	for typ := range schemas {
		types = append(types, typ)
	}
	sort.Strings(types)
	for _, typ := range types {
		if err := checkErrorCodePatternInFields(typ, schemas[typ].Fields, canonical); err != nil {
			return err
		}
	}
	return nil
}

func checkErrorCodePatternInFields(prefix string, fields []contractspec.Field, canonical string) error {
	for _, field := range fields {
		path := prefix + "." + field.Name
		if err := checkPlugErrorsPattern(path, field.Pattern, canonical); err != nil {
			return err
		}
		for _, pattern := range field.KeyPatterns {
			if err := checkPlugErrorsPattern(path+".key_patterns", pattern, canonical); err != nil {
				return err
			}
		}
		switch field.Name {
		case "error", "on_violation", "plug_error":
			if field.Pattern != canonical {
				return fmt.Errorf("%s.pattern must equal canonical error-code pattern", path)
			}
		case "errors", "wire_mappings":
			if field.Pattern != "" && field.Pattern != canonical {
				return fmt.Errorf("%s.pattern must equal canonical error-code pattern", path)
			}
			for _, pattern := range field.KeyPatterns {
				if pattern != canonical {
					return fmt.Errorf("%s.key_patterns must equal canonical error-code pattern", path)
				}
			}
		}
		if err := checkErrorCodePatternInFields(path, field.Fields, canonical); err != nil {
			return err
		}
		if err := checkErrorCodePatternInFields(path, field.ItemFields, canonical); err != nil {
			return err
		}
	}
	return nil
}

// allowedErrorPatternExceptions 是不应使用完整错误码引用的少数合法例外：
// 错误模块自身 ID，以及 HTTP 响应里限定 base/Common* 的 fallback 映射。
var allowedErrorPatternExceptions = map[string]bool{
	"plug.errors.id": true,
	"plug.protocol.http.response.wire_mapping_fallback": true,
}

func checkPlugErrorsPattern(path, pattern, canonical string) error {
	if pattern == "" || pattern == canonical || !strings.Contains(pattern, `plug\.errors`) {
		return nil
	}
	base := strings.TrimSuffix(path, ".key_patterns")
	if strings.HasSuffix(path, ".key_patterns") && allowedErrorPatternExceptions[base] {
		return nil
	}
	if !strings.HasSuffix(path, ".key_patterns") && allowedErrorPatternExceptions[path] {
		return nil
	}
	return fmt.Errorf("%s contains plug.errors pattern but does not equal canonical error-code pattern", path)
}

func enumStrings(values []any) []string {
	out := make([]string, 0, len(values))
	for _, raw := range values {
		if value, ok := raw.(string); ok {
			out = append(out, value)
		}
	}
	return out
}

func render(v values) ([]byte, error) {
	var b strings.Builder
	b.WriteString("// Code generated by gen_contract_rules from contracts/_meta; DO NOT EDIT.\n\n")
	b.WriteString("package contractspec\n\n")
	b.WriteString("const (\n")
	writeConst(&b, "RuleErrorCodePattern", v.errorCodePattern)
	writeConst(&b, "RuleMediaTypePattern", v.mediaTypePattern)
	writeConst(&b, "RuleToolVersionPattern", v.toolVersionPattern)
	writeConst(&b, "RuleVersionNumberPattern", v.versionNumberPattern)
	writeConst(&b, "RuleSnakeNamePattern", v.snakeNamePattern)
	b.WriteString(")\n\n")
	writeList(&b, "RuleRBACPermissionActions", v.rbacActions)
	writeList(&b, "RuleQueryCRUDKinds", v.queryCRUDKinds)
	writeList(&b, "RuleLogFieldAspectGroups", v.logFieldGroups)
	out, err := format.Source([]byte(b.String()))
	if err != nil {
		return nil, fmt.Errorf("format generated rules: %w", err)
	}
	return out, nil
}

func writeConst(b *strings.Builder, name, value string) {
	fmt.Fprintf(b, "\t%s = %s\n", name, strconv.Quote(value))
}

func writeList(b *strings.Builder, name string, values []string) {
	fmt.Fprintf(b, "var %s = []string{\n", name)
	for _, value := range values {
		fmt.Fprintf(b, "\t%s,\n", strconv.Quote(value))
	}
	b.WriteString("}\n\n")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-contract-rules:", err)
	os.Exit(1)
}
