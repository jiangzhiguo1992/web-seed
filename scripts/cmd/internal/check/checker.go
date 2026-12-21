// Package check 实现契约校验：结构、ID、引用、写归属与生成字段一致性。
//
// 覆盖 data.*、capabilities.*、features.* 的字段规范、索引登记与交叉引用；
// 不覆盖 OpenAPI 结构、SQL 语义与生成物 diff（分别由 gen_openapi、sqlc、make gen-check 负责）。
package check

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
	"github.com/yourorg/web-seed/scripts/cmd/internal/stepclosure"
	"go.yaml.in/yaml/v4"
)

type Schema = contractspec.Schema
type Targets = contractspec.Targets
type ValueTypes = contractspec.ValueTypes
type SchemaKind = contractspec.SchemaKind
type CustomValueType = contractspec.CustomValueType
type Rule = contractspec.Rule
type ValueTypeFamily = contractspec.ValueTypeFamily
type Field = contractspec.Field

var baseColumns = []string{"id", "status", "created_at", "updated_at", "deleted_at"}

type Checker struct {
	root                 string
	errs                 []string
	schemaCache          map[string]*Schema
	schemaCacheErr       map[string]error
	schemaIndex          *contractspec.SchemaIndex
	yamlCache            map[string]map[string]any
	typeExprCache        map[string]typeExprCacheEntry
	rawFlowOpsCache      map[string]*rawFlowOp
	featureFlowsCache    map[string]map[string]any
	featureFlowDocsCache []*featureFlowDoc
	flowRuleIDsCache     map[string]bool
	projectNameValue     string
	projectNameLoaded    bool
	tableOwners          map[string]string
	baseID               string
	inheritedCols        map[string]map[string]bool
	declaredRuleIDs      map[string]bool
	queryIDs             map[string]string
	queryTables          map[string]map[string]bool
	tableIndexes         map[string][]tableIndex
	tablePrimaryKey      map[string][]string
	cacheEntries         map[string]storageCacheEntry
	archiveEntries       map[string]storageArchiveEntry
	storageTables        map[string]string
	tableObjects         map[string]map[string]bool
	objectNames          map[string]string
	tableTargets         contractspec.Targets
	entityTargets        contractspec.Targets
	queryTargets         contractspec.Targets

	// 实体与查询解析索引。
	tableColumns              map[string]map[string]columnMeta
	tableDocs                 map[string]map[string]any
	tableRel                  map[string]string
	tableTypeFamilies         map[string]bool
	entityDocs                []entityDoc
	entityBaseDoc             map[string]any
	entityBaseFields          []entityFieldInfo
	entities                  map[string]*entityInfo
	entityOrder               []string
	queries                   map[string]*queryInfo
	declaredWrites            map[string]bool
	queryDocs                 []queryDoc
	queryDupIDs               map[string]bool
	queryOrder                []string
	enumValues                map[string]map[string]bool
	enumValueOrder            map[string][]string
	enumIDs                   map[string]bool
	errCodeSet                map[string]bool
	wireErrSet                map[string]bool
	frontendErrSet            map[string]bool
	frontendErrFull           map[string]bool
	backendErrSet             map[string]bool
	backendErrFull            map[string]bool
	internalWireTarget        map[string]string
	platformInternalTarget    map[string]string
	errorStatus               map[string]int
	errorBizCode              map[string]int
	constraintViolationErrors map[string]string
	constraintColumns         map[string]map[string]bool
	permissionSet             map[string]bool
	methodReturns             map[string]map[string]returnType
	methodTypeDefs            map[string]map[string]any
	serviceQueries            map[string]map[string]bool
	serviceCalls              map[string]map[string]bool
	serviceRules              map[string]map[string]bool
	serviceStepRules          map[string]map[string]bool
	serviceStepErrors         map[string]map[string]bool
	serviceRequiredParams     map[string]map[string]bool
	serviceParamNullable      map[string]map[string]bool
	serviceParamDecls         map[string]map[string]string
	serviceStepIDs            map[string]bool
	flowStepIDs               map[string]bool
	serviceStepReturns        map[string]map[string]returnType
	stepService               map[string]string
	serviceUsedBy             map[string]map[string]bool
	serviceUsedByDeclared     map[string]map[string]bool
	serviceQueueSteps         map[string]map[string]bool
	cronIDs                   map[string]bool
	cronServices              map[string]string
	cronStartSteps            map[string]map[string]bool
	cronStopSteps             map[string]map[string]bool
	stepCronRefs              map[string]string
	lifecycleActionRules      map[string]map[string]bool
	lifecycleActionErrors     map[string]map[string]bool
	lifecycleRefs             map[string]bool
	lifecycleGateLifecycle    map[string]string
	validationRefs            map[string]map[string]bool
	validationErrors          map[string]string
	closure                   *stepclosure.Model
	constraintRefs            map[string]map[string]bool
	constraintIDs             map[string]bool
	serviceErrorClosure       map[string]map[string]bool
	pageParamTypes            map[string]map[string]string
	pageTypeFamilies          map[string]string
	pageFlowOps               map[string]pageFlowOp
	serviceIDs                map[string]bool
	serviceOwner              map[string]string
	serviceKind               map[string]string
	httpOps                   map[string]httpOpInfo
	externalProtocolOps       map[string]externalProtocolOperation
	httpFiles                 map[string]bool
	httpRouteVersion          string
	httpRouteVersions         map[string]map[string]bool
	httpRoutes                map[string]httpRoutePolicy
	httpRouteRel              string
	authInjectedParams        map[string]bool
	ruleIDSet                 map[string]bool
	errorUsedBy               map[string][]i18nusage.Ref
	i18nTexts                 map[string]bool
	errorI18n                 map[string]string
	httpUsedCodes             map[string]bool
	httpUsedRequestHeaders    map[string]bool
	httpUsedResponseHeaders   map[string]bool
	flowIDs                   map[string]bool
	routeIDSet                map[string]bool
	routePaths                map[string]string
	pageRouteByPage           map[string]string
	flowOperations            map[string]map[string]bool
	flowOwnerClient           map[string]string
	initsDoc                  map[string]any
	initsRel                  string
	initsBackendIDs           map[string]bool
	flowOperationRules        map[string]map[string]map[string]bool
	flowOperationBackend      map[string]map[string]map[string]bool
	flowOperationProtocols    map[string]map[string]map[string]bool
	flowStepProtocol          map[string]string
	flowOpParams              map[string]map[string]string
	flowOpParamRequired       map[string]map[string]bool
	flowOpParamNullable       map[string]map[string]bool
	flowOpReturns             map[string]map[string]returnType
	flowOpStepErrors          map[string]map[string]map[string]bool
	flowOpErrorClosure        map[string]map[string]bool
	flowOpStepRules           map[string]map[string]map[string]bool
	flowOperationCallGraph    map[string]map[string]bool
	protocolIDs               map[string]bool
	clients                   map[string]clientInfo
	pages                     map[string]*pageInfo
	topicRegistry             map[string]*topicInfo
	topicsLoaded              bool
	widgetRegistry            map[string]widgetSpec
	widgetGroup               map[string]string
	widgetMembers             map[string][]string
	widgetRegistryLoaded      bool
	widgetRegistryErr         bool
	lifecycleStates           map[string]map[string]bool
	lifecycleActionStates     map[string]map[string]map[string]bool
	lifecycleSubjectTables    map[string]map[string]bool
	lifecycleSubjectEntities  map[string]map[string]bool
	lifecycleSubjectDims      map[string]map[string]bool
	queryReturnTypes          map[string]map[string]returnType
	queuePayloads             map[string]map[string]payloadField
	queueErrors               map[string]map[string]bool
	cronErrors                map[string]map[string]bool
	configParams              map[string]configParam
	configParamsLoaded        bool
	inlineSeq                 int
	nodeKinds                 map[string]contractspec.SchemaKind
	propertyKeys              []contractspec.Field
	valueTypes                contractspec.ValueTypes
	strictHTTP                bool
	allowMissingRuleTests     bool
	skipCodeLayout            bool
	loadedMeta                map[string]bool
	ruleOwner                 map[string]string
	stepQueryPattern          string
	stepServicePattern        string
	lifecycleColumns          map[string]map[string]bool
	featureDocs               map[string]*featureContainerDoc
	featureDocsLoaded         bool
	featureDocOrder           []string
}

// Options 控制只在契约夹具中使用的校验豁免；生产 contract-check 使用零值。
type Options struct {
	AllowMissingRuleTests bool
	// SkipCodeLayout 供只复制 contracts 的夹具跳过代码目录存在性与反向校验。
	SkipCodeLayout bool
}

// Run 执行全部契约校验并返回错误列表。
func Run(root string) []string {
	return RunWithOptions(root, Options{})
}

// RunWithOptions 供 contract-new 等局部夹具显式关闭测试工具链依赖。
func RunWithOptions(root string, opts Options) []string {
	c := &Checker{root: root, strictHTTP: true, allowMissingRuleTests: opts.AllowMissingRuleTests, skipCodeLayout: opts.SkipCodeLayout}
	c.run()
	return c.errs
}

// rulef 追加带稳定规则 ID 的错误，AI/CI 可直接按 [rule-id] 检索。
// 未登记的 rule ID 先报 schema.rules，避免动态 rule 绕过生成映射。
func (c *Checker) rulef(rule, format string, args ...any) {
	if !knownRuleIDs[rule] {
		c.errs = append(c.errs, fmt.Sprintf("[schema.rules] unregistered rule id %q", rule))
	}
	c.errs = append(c.errs, fmt.Sprintf("[%s] %s", rule, fmt.Sprintf(format, args...)))
}

func (c *Checker) run() {
	c.rawFlowOpsCache = nil
	c.featureFlowsCache = nil
	c.featureFlowDocsCache = nil
	c.flowRuleIDsCache = nil
	c.schemaIndex = nil
	c.yamlCache = map[string]map[string]any{}
	c.typeExprCache = map[string]typeExprCacheEntry{}
	defer func() {
		c.yamlCache = nil
		c.typeExprCache = nil
	}()
	c.checkContractProseQuotes()
	c.checkFieldPlacement()
	c.checkDoNotDuplicates()
	c.checkModules()
	c.checkErrorFiles()
	c.loadClients()
	c.checkClientModules()
	c.checkModuleInventory()
	c.checkClientInventory()
	c.checkProjectApps()
	c.checkPlatformContracts()
	c.checkRbac()
	tableSchema, err := c.loadSchemaByType("data.tables")
	if err != nil {
		c.rulef("schema.load", "load tables schema: %v", err)
		return
	}
	enumSchema, err := c.loadSchemaByType("data.enums")
	if err != nil {
		c.rulef("schema.load", "load enums schema: %v", err)
		return
	}
	entitySchema, err := c.loadSchemaByType("data.entities")
	if err != nil {
		c.rulef("schema.load", "load entities schema: %v", err)
		return
	}
	querySchema, err := c.loadSchemaByType("data.queries")
	if err != nil {
		c.rulef("schema.load", "load queries schema: %v", err)
		return
	}
	storageSchema, err := c.loadSchemaByType("data.storage")
	if err != nil {
		c.rulef("schema.load", "load storage schema: %v", err)
		return
	}

	c.valueTypes = tableSchema.ValueTypes
	c.invalidateTypeExprCache()
	c.checkSharedTypes(tableSchema)
	c.tableTargets = tableSchema.Targets
	c.entityTargets = entitySchema.Targets
	c.queryTargets = querySchema.Targets
	c.loadQueryIndex(querySchema)
	c.loadStorageTableIndex()
	c.tableTypeFamilies = map[string]bool{}
	for name := range tableSchema.ValueTypes.TypeFamilies {
		c.tableTypeFamilies[name] = true
	}
	for name := range tableSchema.ValueTypes.CustomTypes {
		c.tableTypeFamilies[name] = true
	}
	tableIDs, cols := c.checkTables(tableSchema)
	c.loadTableColumns(tableIDs)
	c.checkColumnRefChains()
	c.checkColumnRefDefaultTypes()
	c.checkIndexLiveOnly(tableIDs)
	c.checkStorage(tableIDs, storageSchema)
	c.loadEntities(entitySchema)
	c.checkRedundancy(tableIDs)
	c.loadTableIndexes(tableIDs)
	c.checkQueryIndexRefs()
	enumValues := c.checkEnums(enumSchema)
	c.enumValues = enumValues
	c.enumIDs = map[string]bool{}
	for id := range enumValues {
		c.enumIDs[id] = true
	}
	c.checkRules(tableSchema)
	c.checkRules(enumSchema)
	c.checkRules(entitySchema)
	c.checkRules(querySchema)
	c.checkRules(storageSchema)
	c.checkCapabilities()
	c.checkFeatureRoutes()
	c.checkQuality()
	c.checkLogFields()
	c.checkArchitecture()
	c.checkI18n()
	c.checkVersions()
	c.checkFeaturePages()
	c.checkRbacRequirements()
	c.checkFeatureWidgets()
	c.checkFeatureTopics()
	c.checkStyles()
	c.checkFeatureFlows()
	c.checkFlowOperationCalls()
	c.checkPlatformInits()
	c.checkErrorUsedBy()
	c.checkReferenceOwners()
	c.checkClientBindings()
	c.checkFeatureDataBoundary()
	c.checkUndeclaredRuleIDs()
	c.checkEnumRefs(tableIDs, cols, enumValues)
	c.checkCapabilityWrites(tableIDs)
	c.checkEntities(entitySchema)
	c.checkValidationRefs()
	c.checkConstraintRefs()
	c.checkQueries(querySchema)
	c.checkQueryStorageRefs()
	c.checkEntityUsedBy()
	c.checkUsedBy(tableIDs)
	c.checkQueryUsedBy()
	c.checkIndex(tableIDs, enumSchema, entitySchema, querySchema)
	c.checkReferences(tableIDs)
	c.checkTypeVocabulary()
	c.checkMetaRegistry()
}

// checkContractProseQuotes 只校验无法由 YAML 解析器发现的结构问题（重复键）。
// 引号、空行、flow/block 与缩进属于纯排版，不应阻断契约校验。
func (c *Checker) checkContractProseQuotes() {
	for _, file := range walkYAML(c.root, "contracts") {
		rel := relPath(c.root, file)
		b, err := os.ReadFile(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", rel, err)
			continue
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(b, &doc); err != nil {
			c.rulef("schema.load", "%s: %v", rel, err)
			continue
		}
		c.checkDuplicateKeys(&doc, rel, "")
	}
}

// checkDuplicateKeys 拒绝同一 mapping 内的重复键，避免 yaml 静默 last-wins。
func (c *Checker) checkDuplicateKeys(n *yaml.Node, rel, path string) {
	if n == nil {
		return
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, child := range n.Content {
			c.checkDuplicateKeys(child, rel, path)
		}
	case yaml.SequenceNode:
		for i, child := range n.Content {
			c.checkDuplicateKeys(child, rel, fmt.Sprintf("%s[%d]", path, i))
		}
	case yaml.MappingNode:
		seen := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i]
			childPath := key.Value
			if path != "" {
				childPath = path + "." + key.Value
			}
			if keyID, ok := yamlKeyID(key); ok {
				if seen[keyID] {
					c.rulef("schema.duplicate-key", "%s: duplicate key %q at %s", rel, key.Value, childPath)
				}
				seen[keyID] = true
			}
			c.checkDuplicateKeys(n.Content[i+1], rel, childPath)
		}
	}
}

// yamlKeyID 区分 YAML 标量 tag，避免 200 与 "200" 被误判为同一键。
func yamlKeyID(n *yaml.Node) (string, bool) {
	if n.Kind != yaml.ScalarNode {
		return "", false
	}
	return n.Tag + "\x00" + n.Value, true
}

var proseScalarFields = map[string]bool{
	"caution": true, "comment": true,
	"consistency": true, "description": true, "display_name": true,
	"error_copy_uniform": true, "explanation": true,
	"generates": true, "handling": true, "id_policy": true, "instead": true,
	"label": true, "message": true, "naming": true, "note": true,
	"on_failure": true, "rationale": true,
	"rate_limit_hint": true, "reason": true, "route_label": true,
	"semantics": true, "storage": true,
	"summary": true, "text": true, "title": true, "ui": true,
	"when": true, "why": true,
}

var proseListFields = map[string]bool{
	"allowed_cases": true, "common_mistakes": true,
	"definition": true, "do_not": true, "forbidden": true,
	"forbidden_usage": true, "global_notes": true, "non_breaking": true,
	"process": true, "scope": true,
}

func (c *Checker) checkProseQuotes(n *yaml.Node, rel string) {
	switch n.Kind {
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, child := range n.Content {
			c.checkProseQuotes(child, rel)
		}
	case yaml.MappingNode:
		versionsContract := filepath.ToSlash(rel) == "contracts/platform/versions.yaml"
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if proseScalarFields[k.Value] {
				switch {
				case v.Kind == yaml.ScalarNode:
					if v.Style != yaml.DoubleQuotedStyle {
						c.rulef("schema.quote", "%s: %s must be double-quoted", rel, k.Value)
					}
				case k.Value == "description" || k.Value == "caution":
					c.rulef("schema.quote", "%s: %s must be a double-quoted string", rel, k.Value)
				}
			}
			if proseListFields[k.Value] && v.Kind == yaml.SequenceNode && !(filepath.ToSlash(rel) == "contracts/features/widgets.yaml" && k.Value == "forbidden") {
				for _, item := range v.Content {
					if item.Kind == yaml.ScalarNode && item.Style != yaml.DoubleQuotedStyle {
						c.rulef("schema.quote", "%s: %s list items must be double-quoted", rel, k.Value)
					}
				}
			}
			if versionsContract && k.Value == "source" {
				switch {
				case v.Kind == yaml.ScalarNode:
					if v.Style != yaml.DoubleQuotedStyle {
						c.rulef("schema.quote", "%s: source must be double-quoted", rel)
					}
				default:
					c.rulef("schema.quote", "%s: source must be a double-quoted string", rel)
				}
			}
			if versionsContract && k.Value == "manifests" && v.Kind == yaml.SequenceNode {
				for _, item := range v.Content {
					if item.Kind == yaml.ScalarNode && item.Style != 0 {
						c.rulef("schema.quote", "%s: manifests items must not be quoted", rel)
					}
				}
			}
			c.checkProseQuotes(v, rel)
		}
	}
}

// checkRules 校验类型级 rules：id/text 非空、id 唯一、implemented_by 有实际输出。
func (c *Checker) checkRules(schema *Schema) {
	c.checkRuleList(schema.Rules, schema.ID)
}

// checkRuleList 是 meta rules 的共用校验。
func (c *Checker) checkRuleList(rules []Rule, where string) {
	seen := map[string]bool{}
	seenText := map[string]bool{}
	for i, r := range rules {
		text := strings.TrimSpace(r.Text)
		if r.ID == "" || text == "" {
			c.rulef("schema.rules", "%s: rules[%d] must have id and text", where, i)
		}
		if seen[r.ID] {
			c.rulef("schema.rules", "%s: duplicate rule id %q", where, r.ID)
		}
		seen[r.ID] = true
		if r.ID != "" {
			if c.ruleOwner == nil {
				c.ruleOwner = map[string]string{}
			}
			if owner, ok := c.ruleOwner[r.ID]; ok && owner != where {
				c.rulef("schema.rules", "%s: rule id %q is already declared by %s", where, r.ID, owner)
			} else {
				c.ruleOwner[r.ID] = where
			}
		}
		if text != "" {
			if seenText[text] {
				c.rulef("schema.rules", "%s: rules[%d] duplicates rule text", where, i)
			}
			seenText[text] = true
		}
		c.checkImplementedBy(r.ID, fmt.Sprintf("%s: rules[%d]", where, i), r.ImplementedBy)
	}
}

// loadSchemaByType 按 type 从 contracts/_meta registry 加载并做工具侧自检。
func (c *Checker) loadSchemaByType(typ string) (*Schema, error) {
	if s, ok := c.schemaCache[typ]; ok {
		return s, nil
	}
	if err, ok := c.schemaCacheErr[typ]; ok {
		return nil, err
	}
	if c.schemaIndex == nil {
		idx, err := contractspec.BuildSchemaIndex(c.root)
		if err != nil {
			if c.schemaCacheErr == nil {
				c.schemaCacheErr = map[string]error{}
			}
			c.schemaCacheErr[typ] = err
			return nil, err
		}
		c.schemaIndex = idx
	}
	s, path, err := c.schemaIndex.LoadByType(typ)
	if err != nil {
		if c.schemaCacheErr == nil {
			c.schemaCacheErr = map[string]error{}
		}
		c.schemaCacheErr[typ] = err
		return nil, err
	}
	if err := validateSchemaMeta(s, path); err != nil {
		if c.schemaCacheErr == nil {
			c.schemaCacheErr = map[string]error{}
		}
		c.schemaCacheErr[typ] = err
		return nil, err
	}
	if c.loadedMeta == nil {
		c.loadedMeta = map[string]bool{}
	}
	c.loadedMeta[typ] = true
	if c.schemaCache == nil {
		c.schemaCache = map[string]*Schema{}
	}
	c.schemaCache[typ] = s
	return s, nil
}

// checkMetaRegistry 拒绝任何未被 checker 加载校验的 meta 类型文件；
// 新增契约类型必须同时接入一个领域校验入口，不能只写字段规范。
func (c *Checker) checkMetaRegistry() {
	files, err := filepath.Glob(filepath.Join(c.root, "contracts/_meta/*.yaml"))
	if err != nil {
		c.rulef("schema.meta-registry", "scan _meta: %v", err)
		return
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			c.rulef("schema.meta-registry", "%s: %v", relPath(c.root, file), err)
			continue
		}
		var head struct {
			ID string `yaml:"id"`
		}
		if err := yaml.Unmarshal(b, &head); err != nil {
			c.rulef("schema.meta-registry", "%s: %v", relPath(c.root, file), err)
			continue
		}
		if !strings.HasPrefix(head.ID, "meta.") {
			c.rulef("schema.meta-registry", "%s: id must be meta.<type>, got %q", relPath(c.root, file), head.ID)
			continue
		}
		typ, ok := contractspec.MetaTypeFromID(head.ID)
		if !ok || contractspec.IsMetaVocabularyID(head.ID) {
			continue
		}
		if !c.loadedMeta[typ] {
			c.rulef("schema.meta-registry", "%s: meta type %q is not loaded by any checker", relPath(c.root, file), typ)
		}
	}
}

func loadSchema(path string) (*Schema, error) {
	s, err := contractspec.LoadSchema(path)
	if err != nil {
		return nil, err
	}
	if err := validateSchemaMeta(s, path); err != nil {
		return nil, err
	}
	return s, nil
}

// validateSchemaMeta 校验 _meta 字段规范自身，避免拼写/类型错误把硬约束降级为无效文本。
// nodes 与 fields 共用同一套字段树校验，避免递归节点成为未校验的旁路。
func validateSchemaMeta(s *Schema, path string) error {
	if err := validateFieldSpec(s.Fields, s.ValueTypes, "fields"); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	nodeNames := make([]string, 0, len(s.Nodes))
	for name := range s.Nodes {
		nodeNames = append(nodeNames, name)
	}
	sort.Strings(nodeNames)
	for _, name := range nodeNames {
		if err := validateFieldSpec(s.Nodes[name], s.ValueTypes, "nodes."+name); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return nil
}

// validateFieldSpec 校验一棵字段树：类型、生成标记、字段名/说明与可选布尔默认值。
func validateFieldSpec(fields []Field, vt ValueTypes, where string) error {
	if err := validateFieldTypes(fields, vt, false); err != nil {
		return err
	}
	if err := validateFieldMarkers(fields); err != nil {
		return err
	}
	if err := validateMetaFields(fields, where); err != nil {
		return err
	}
	return validateSchemaDefaults(fields)
}

func loadYAML(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw any
	if err := yaml.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	m, ok := normalizeYAMLKeys(raw).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: top-level map required", path)
	}
	return m, nil
}

// loadYAML 在单次 Checker.run 内缓存已解析文档；返回深拷贝，避免调用方的就地归一化污染缓存。
func (c *Checker) loadYAML(path string) (map[string]any, error) {
	if c.yamlCache == nil {
		// 单测会复用 Checker 多次改写同一临时文件；只有完整 run 才启用运行内缓存。
		return loadYAML(path)
	}
	if doc, ok := c.yamlCache[path]; ok {
		return cloneYAMLValue(doc).(map[string]any), nil
	}
	doc, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	c.yamlCache[path] = cloneYAMLValue(doc).(map[string]any)
	return doc, nil
}

func cloneYAMLValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = cloneYAMLValue(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = cloneYAMLValue(item)
		}
		return out
	default:
		return value
	}
}

func filterFields(fields []Field, names map[string]bool) []Field {
	out := make([]Field, 0, len(fields))
	for _, f := range fields {
		if names[f.Name] {
			out = append(out, f)
		}
	}
	return out
}

// resolveTableID 把 data.storage.* 表引用解析为 data.tables.* 逻辑表 ID；其它引用原样返回。
func (c *Checker) resolveTableID(ref string) string {
	if id, ok := c.storageTables[ref]; ok {
		return id
	}
	return ref
}

// loadStorageTableIndex 提前读取 storage.tables 的寻址键，供查询与实体在 storage 校验前解析表引用。
func (c *Checker) loadStorageTableIndex() {
	if c.root == "" {
		return
	}
	doc, err := c.loadYAML(filepath.Join(c.root, "contracts/data/storage.yaml"))
	if err != nil {
		return
	}
	tables, _ := asMap(doc["tables"])
	c.storageTables = map[string]string{}
	for engine, rawDatabases := range tables {
		databases, _ := asMap(rawDatabases)
		for database, raw := range databases {
			entries, _ := asMap(raw)
			for key, rawEntry := range entries {
				entry, _ := asMap(rawEntry)
				if entry == nil {
					continue
				}
				if _, archive := entry["archive_of"]; archive {
					continue
				}
				table, _ := entry["table"].(string)
				if table != "" {
					c.storageTables[contractid.StorageTableID(engine, database, key)] = table
				}
			}
		}
	}
	for _, q := range c.queries {
		for i, ref := range q.Targets {
			q.Targets[i] = c.resolveTableID(ref)
		}
		for i, ref := range q.Writes {
			q.Writes[i] = c.resolveTableID(ref)
		}
		c.queryTables[q.ID] = q.tableSet()
	}
}
