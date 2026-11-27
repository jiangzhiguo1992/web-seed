// pages.go 校验 feature.pages 的结构、布局、协议绑定与跨契约引用。
//
// 顶层与 map/list 槽位结构由 _meta/feature.pages.yaml 的 validateDoc 校验；
// 这里负责：数据源/动作索引、元素布局、HTTP 绑定、字段来源与引用存在性。
package check

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// pageCallInfo 是页面动作的一次 service/HTTP 调用。
type pageCallInfo struct {
	Capability string
	Operation  string
	Params     map[string]any
}

// pageActionInfo 是页面动作的调用与参数摘要。
type pageActionInfo struct {
	Calls   []pageCallInfo
	Params  map[string]any
	OnError []string
}

// pageDataInfo 是页面查询数据源。
type pageDataInfo struct {
	Capability string
	Operation  string
	Params     map[string]any
}

// pageElementInfo 是布局元素。
type pageElementInfo struct {
	ID      string
	Region  string
	Kind    string
	Field   string
	Fields  []string
	Action  string
	Data    string
	Actions []string
	Source  string
}

// pageInfo 是 feature.pages 的解析索引。
type pageInfo struct {
	ID          string
	Route       string
	Data        map[string]pageDataInfo
	Actions     map[string]pageActionInfo
	Layout      []pageElementInfo
	Elements    map[string]pageElementInfo
	Fields      map[string]bool
	FieldWidget map[string]string
	Filters     map[string]bool
	ViewStates  map[string]bool
}

func (c *Checker) checkFeaturePages() {
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		c.rulef("schema.load", "load feature.pages schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	c.loadPageIndex()
	lifecycleIDs, lifecycleActions, lifecycleStates := c.pageLifecycleIndex()
	serviceIDs := c.pageServiceIndex()
	routeIDs := c.pageRouteIndex()
	eventNames := c.analyticsEventNames()
	c.pageParamTypes = c.buildPageParamTypes()
	c.pageTypeFamilies = c.loadPageTypeFamilies()
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", relPath(c.root, file), err)
			continue
		}
		rel := relPath(c.root, file)
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkTargetFileName(schema, filepath.Base(file), rel)
		c.checkStability(doc, rel)
		c.checkPageViewStates(rel, doc)
		c.checkPageLimits(rel, doc)
		stem := strings.TrimSuffix(filepath.Base(file), ".yaml")
		id, _ := doc["id"].(string)
		if want := schema.Targets.FileID(filepath.Base(file)); id != want {
			c.rulef("page-structure", "%s: id %q must be %q", rel, id, want)
		}
		if page, _ := doc["page"].(string); page != stem {
			c.rulef("page-structure", "%s: page %q must be %q", rel, page, stem)
		}
		pi := c.pages[id]
		if pi == nil {
			continue
		}
		if route, _ := doc["route"].(string); route != "" && routeIDs != nil && !routeIDs[route] {
			c.rulef("page-refs", "%s: unknown route %s", rel, route)
		}
		lifecycleID := pageLifecycleID(doc)
		c.checkPageAnalytics(rel, doc, eventNames)
		c.checkPageActionLifecycle(rel, doc)
		c.checkPageFieldRefs(rel, doc)
		c.checkPageLayout(rel, doc, pi)
		c.checkPageProtocol(rel, pi)
		c.checkPageNode(rel, doc, lifecycleID, lifecycleIDs, lifecycleActions, lifecycleStates, serviceIDs, routeIDs)
	}
}

// loadPageIndex 解析全部页面为索引；幂等，供 flows/scenario 复用。
func (c *Checker) loadPageIndex() map[string]*pageInfo {
	if c.pages != nil {
		return c.pages
	}
	c.pages = map[string]*pageInfo{}
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		return c.pages
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		id, _ := doc["id"].(string)
		if id == "" {
			continue
		}
		c.pages[id] = buildPageInfo(id, doc)
	}
	return c.pages
}

// buildPageInfo 从页面文档构建解析索引；不做校验。
func buildPageInfo(id string, doc map[string]any) *pageInfo {
	pi := &pageInfo{
		ID:          id,
		Data:        map[string]pageDataInfo{},
		Actions:     map[string]pageActionInfo{},
		Elements:    map[string]pageElementInfo{},
		Fields:      map[string]bool{},
		FieldWidget: map[string]string{},
		Filters:     map[string]bool{},
		ViewStates:  map[string]bool{},
	}
	pi.Route, _ = doc["route"].(string)
	for key, raw := range asMapValue(doc["data"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		capability, _ := item["capability"].(string)
		operation, _ := item["operation"].(string)
		pi.Data[key] = pageDataInfo{Capability: capability, Operation: operation, Params: asMapValue(item["params"])}
	}
	for name, raw := range asMapValue(doc["actions"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		info := pageActionInfo{Params: asMapValue(item["params"])}
		for _, rawCall := range asList(item["calls"]) {
			call, _ := asMap(rawCall)
			if call == nil {
				continue
			}
			capability, _ := call["capability"].(string)
			operation, _ := call["operation"].(string)
			info.Calls = append(info.Calls, pageCallInfo{Capability: capability, Operation: operation, Params: asMapValue(call["params"])})
		}
		for _, rawErr := range asList(item["on_error"]) {
			entry, _ := asMap(rawErr)
			if code := stringValue(entry["error"]); code != "" {
				info.OnError = append(info.OnError, code)
			}
		}
		pi.Actions[name] = info
	}
	for _, raw := range asList(doc["layout"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		el := pageElementInfo{
			ID:      stringValue(item["id"]),
			Region:  stringValue(item["region"]),
			Kind:    stringValue(item["kind"]),
			Field:   stringValue(item["field"]),
			Action:  stringValue(item["action"]),
			Data:    stringValue(item["data"]),
			Source:  stringValue(item["source"]),
			Fields:  stringList(item["fields"]),
			Actions: stringList(item["actions"]),
		}
		pi.Layout = append(pi.Layout, el)
		pi.Elements[el.ID] = el
	}
	for _, raw := range asList(doc["fields"]) {
		item, _ := asMap(raw)
		if name := stringValue(item["name"]); name != "" {
			pi.Fields[name] = true
			pi.FieldWidget[name] = stringValue(item["widget"])
		}
	}
	for _, raw := range asList(doc["filters"]) {
		item, _ := asMap(raw)
		if name := stringValue(item["name"]); name != "" {
			pi.Filters[name] = true
		}
	}
	for key := range asMapValue(doc["view_states"]) {
		pi.ViewStates[key] = true
	}
	return pi
}

// checkPageViewStates 强制页面四态：loading/error/forbidden，以及 empty 或 idle。
func (c *Checker) checkPageViewStates(rel string, doc map[string]any) {
	states, _ := asMap(doc["view_states"])
	if states == nil {
		return
	}
	for _, key := range []string{"loading", "error", "forbidden"} {
		if _, ok := states[key]; !ok {
			c.rulef("page-structure", "%s: view_states missing %s", rel, key)
		}
	}
	if _, ok := states["empty"]; !ok {
		if _, ok := states["idle"]; !ok {
			c.rulef("page-structure", "%s: view_states requires empty or idle", rel)
		}
	}
	actions, _ := asMap(doc["actions"])
	for key, raw := range states {
		state, _ := asMap(raw)
		action, _ := state["action"].(string)
		if action == "" {
			continue
		}
		if _, ok := actions[action]; !ok {
			c.rulef("page-refs", "%s: view_states.%s.action %s is not a page action", rel, key, action)
		}
	}
}

// checkPageLimits 校验页面数值边界的顺序关系。
func (c *Checker) checkPageLimits(rel string, doc map[string]any) {
	if p, ok := asMap(doc["pagination"]); ok {
		if def, ok := toInt(p["limit_default"]); ok {
			if max, ok := toInt(p["limit_max"]); ok && def > max {
				c.rulef("page-limits", "%s: pagination.limit_default %d must be <= limit_max %d", rel, def, max)
			}
		}
	}
	for i, raw := range asList(doc["fields"]) {
		f, _ := asMap(raw)
		if min, ok := toInt(f["minLength"]); ok {
			if max, ok := toInt(f["maxLength"]); ok && min > max {
				c.rulef("page-limits", "%s: fields[%d].minLength %d must be <= maxLength %d", rel, i, min, max)
			}
		}
	}
}

// checkPageLayout 校验元素布局的穷尽性、kind 字段形状与字段/动作绑定。
func (c *Checker) checkPageLayout(rel string, doc map[string]any, pi *pageInfo) {
	if len(pi.Layout) == 0 {
		c.rulef("page-structure", "%s: layout must not be empty", rel)
		return
	}
	actionBind := map[string]int{}
	fieldPlaced := map[string]bool{}
	elementIDs := map[string]bool{}
	dataUsed := map[string]bool{}
	filterCount := 0
	paginationCount := 0
	formFieldsByAction := map[string]map[string]bool{}
	tableData := map[string]bool{}
	for _, el := range pi.Layout {
		where := fmt.Sprintf("%s.layout.%s", rel, el.ID)
		if el.ID != "" {
			if elementIDs[el.ID] {
				c.rulef("page-structure", "%s: duplicate layout element id %s", rel, el.ID)
			}
			elementIDs[el.ID] = true
		}
		switch el.Kind {
		case "field":
			if el.Field == "" || len(el.Fields) > 0 || el.Action != "" || el.Data != "" || len(el.Actions) > 0 || el.Source != "" {
				c.rulef("page-layout", "%s: field element requires field only", where)
			}
			if el.Field != "" && !pi.Fields[el.Field] {
				c.rulef("page-layout", "%s: unknown field %s", where, el.Field)
			}
			fieldPlaced[el.Field] = true
		case "form":
			if el.Action == "" || len(el.Fields) == 0 || el.Field != "" {
				c.rulef("page-layout", "%s: form element requires action and fields", where)
			}
			if el.Source != "" && el.Source != "page" && el.Source != "row" {
				c.rulef("page-layout", "%s: form source must be page or row", where)
			}
			if el.Source == "row" {
				if el.Data == "" {
					c.rulef("page-layout", "%s: row form requires data", where)
				}
			} else if el.Data != "" {
				c.rulef("page-layout", "%s: only a row form may declare data", where)
			}
			if _, ok := pi.Actions[el.Action]; !ok {
				c.rulef("page-layout", "%s: unknown action %s", where, el.Action)
			}
			actionBind[el.Action]++
			formFieldsByAction[el.Action] = map[string]bool{}
			for _, action := range el.Actions {
				if _, ok := pi.Actions[action]; !ok {
					c.rulef("page-layout", "%s: unknown auxiliary action %s", where, action)
					continue
				}
				actionBind[action]++
				formFieldsByAction[action] = map[string]bool{}
			}
			for _, field := range el.Fields {
				if !pi.Fields[field] {
					c.rulef("page-layout", "%s: unknown field %s", where, field)
					continue
				}
				if pi.FieldWidget[field] == "" {
					c.rulef("page-layout", "%s: form field %s must declare widget", where, field)
				}
				fieldPlaced[field] = true
				formFieldsByAction[el.Action][field] = true
				for _, action := range el.Actions {
					if formFieldsByAction[action] != nil {
						formFieldsByAction[action][field] = true
					}
				}
			}
		case "table":
			if el.Data == "" || len(el.Fields) == 0 || el.Field != "" || el.Action != "" || el.Source != "" {
				c.rulef("page-layout", "%s: table element requires data and fields only", where)
			}
			c.checkDataColumns(where, pi, el.Data, el.Fields, fieldPlaced)
			dataUsed[el.Data] = true
			tableData[el.Data] = true
			for _, action := range el.Actions {
				if _, ok := pi.Actions[action]; !ok {
					c.rulef("page-layout", "%s: unknown action %s", where, action)
					continue
				}
				actionBind[action]++
				if !actionHasSource(pi.Actions[action], "row") {
					c.rulef("page-layout", "%s: table action %s must read at least one row.* parameter", where, action)
				}
			}
		case "detail":
			if el.Data == "" || len(el.Fields) == 0 || el.Field != "" || el.Action != "" || len(el.Actions) > 0 || el.Source != "" {
				c.rulef("page-layout", "%s: detail element requires data and fields only", where)
			}
			c.checkDataColumns(where, pi, el.Data, el.Fields, fieldPlaced)
			dataUsed[el.Data] = true
		case "button":
			if el.Action == "" || el.Field != "" || len(el.Fields) > 0 || el.Data != "" || len(el.Actions) > 0 || el.Source != "" {
				c.rulef("page-layout", "%s: button element requires action only", where)
			}
			if _, ok := pi.Actions[el.Action]; !ok {
				c.rulef("page-layout", "%s: unknown action %s", where, el.Action)
			}
			actionBind[el.Action]++
		case "filters":
			filterCount++
			if el.Field != "" || len(el.Fields) > 0 || el.Action != "" || el.Data != "" || len(el.Actions) > 0 || el.Source != "" {
				c.rulef("page-layout", "%s: filters element takes no field/action/data", where)
			}
		case "pagination":
			paginationCount++
			if el.Data == "" || el.Field != "" || len(el.Fields) > 0 || el.Action != "" || len(el.Actions) > 0 || el.Source != "" {
				c.rulef("page-layout", "%s: pagination element requires data only", where)
			}
			if _, ok := pi.Data[el.Data]; !ok {
				c.rulef("page-layout", "%s: unknown data key %s", where, el.Data)
			}
			dataUsed[el.Data] = true
		case "copy":
			if el.Field != "title" && el.Field != "description" {
				c.rulef("page-layout", "%s: copy element field must be title or description", where)
			}
			if len(el.Fields) > 0 || el.Action != "" || el.Data != "" || len(el.Actions) > 0 || el.Source != "" {
				c.rulef("page-layout", "%s: copy element takes field only", where)
			}
			if pageCopy, _ := asMap(doc["copy"]); pageCopy == nil || pageCopy[el.Field] == nil {
				c.rulef("page-layout", "%s: copy.%s is not declared", where, el.Field)
			}
		}
	}
	for _, el := range pi.Layout {
		if el.Kind == "form" && el.Source == "row" && el.Data != "" && !tableData[el.Data] {
			c.rulef("page-layout", "%s.layout.%s: row form data %s has no table element", rel, el.ID, el.Data)
		}
	}
	for name := range pi.Actions {
		if actionBind[name] != 1 {
			c.rulef("page-layout", "%s: action %s must be bound by exactly one layout element, got %d", rel, name, actionBind[name])
		}
	}
	for name := range pi.Fields {
		if !fieldPlaced[name] {
			c.rulef("page-layout", "%s: field %s is not placed in layout", rel, name)
		}
	}
	for key := range pi.Data {
		if !dataUsed[key] {
			c.rulef("page-layout", "%s: data key %s is not consumed by layout", rel, key)
		}
	}
	if len(pi.Filters) > 0 && filterCount != 1 {
		c.rulef("page-layout", "%s: filters require exactly one filters element, got %d", rel, filterCount)
	}
	if len(pi.Filters) == 0 && filterCount > 0 {
		c.rulef("page-layout", "%s: filters element requires page filters", rel)
	}
	if _, ok := asMap(doc["pagination"]); ok {
		if paginationCount != 1 {
			c.rulef("page-layout", "%s: pagination requires exactly one pagination element, got %d", rel, paginationCount)
		}
	} else if paginationCount > 0 {
		c.rulef("page-layout", "%s: pagination element requires page pagination", rel)
	}
	// 动作参数决定触发上下文：form.* 必须由绑定 form 声明，row.* 只能来自 table 或 row form。
	for name, action := range pi.Actions {
		formParams := sourceLeafSet(action, "form")
		rowParams := sourceLeafSet(action, "row")
		if len(formParams) > 0 {
			bound := formFieldsByAction[name]
			for param := range formParams {
				if !bound[param] {
					c.rulef("page-layout", "%s: action %s reads form.%s but no bound form field declares it", rel, name, param)
				}
			}
		}
		if len(rowParams) > 0 && !actionBoundToRow(pi, name) {
			c.rulef("page-layout", "%s: action %s reads row.* but is not a table action or row form", rel, name)
		}
		if len(rowParams) == 0 {
			for _, el := range pi.Layout {
				rowForm := el.Kind == "form" && el.Source == "row" && (el.Action == name || containsStringValue(el.Actions, name))
				rowTable := el.Kind == "table" && containsStringValue(el.Actions, name)
				if rowForm || rowTable {
					c.rulef("page-layout", "%s: action %s has no row.* parameter but is bound to row context", rel, name)
				}
			}
		}
	}
}

func (c *Checker) checkDataColumns(where string, pi *pageInfo, dataKey string, columns []string, placed map[string]bool) {
	data, ok := pi.Data[dataKey]
	if !ok {
		c.rulef("page-layout", "%s: unknown data key %s", where, dataKey)
		return
	}
	allowed := c.serviceResponseFields(data.Capability)
	for _, column := range columns {
		if !pi.Fields[column] {
			c.rulef("page-layout", "%s: unknown field %s", where, column)
		}
		if len(allowed) > 0 {
			if _, ok := allowed[column]; !ok {
				c.rulef("page-layout", "%s: column %s is not returned by %s", where, column, data.Capability)
			}
		}
		placed[column] = true
	}
}

func actionHasSource(action pageActionInfo, prefix string) bool {
	return len(sourceLeafSet(action, prefix)) > 0
}

func actionBoundToRow(pi *pageInfo, action string) bool {
	for _, el := range pi.Layout {
		if el.Kind == "form" && el.Source == "row" && (el.Action == action || containsStringValue(el.Actions, action)) {
			return true
		}
		if el.Kind == "table" && containsStringValue(el.Actions, action) {
			return true
		}
	}
	return false
}

func containsStringValue(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

// checkPageProtocol 校验页面与 HTTP operation 的双向绑定。
func (c *Checker) checkPageProtocol(rel string, pi *pageInfo) {
	dataOps := map[string]string{}
	actionOps := map[string]string{}
	actionCodes := map[string]map[string]bool{}
	for key, data := range pi.Data {
		if data.Operation == "" {
			c.rulef("page-protocol", "%s: data.%s requires operation", rel, key)
			continue
		}
		c.checkPageOperation(rel, "data."+key, data.Operation, data.Capability, pi.ID)
		dataOps[data.Operation] = key
	}
	for name, action := range pi.Actions {
		codes := map[string]bool{}
		for i, call := range action.Calls {
			where := fmt.Sprintf("actions.%s.calls[%d]", name, i)
			if call.Operation == "" {
				c.rulef("page-protocol", "%s: %s requires operation", rel, where)
				continue
			}
			c.checkPageOperation(rel, where, call.Operation, call.Capability, pi.ID)
			actionOps[call.Operation] = name
			if op, ok := c.httpOps[call.Operation]; ok {
				for code := range op.Codes {
					codes[code] = true
				}
			}
		}
		actionCodes[name] = codes
	}
	for opID, op := range c.httpOps {
		if !containsString(op.UsedBy, pi.ID) {
			continue
		}
		if strings.EqualFold(op.Method, "GET") {
			if dataOps[opID] == "" {
				c.rulef("page-protocol", "%s: GET operation %s must be bound by a data.operation", rel, opID)
			}
			continue
		}
		if actionOps[opID] == "" {
			c.rulef("page-protocol", "%s: operation %s must be bound by an action call", rel, opID)
		}
	}
	for name, action := range pi.Actions {
		codes := actionCodes[name]
		for _, code := range action.OnError {
			if !codes[code] {
				c.rulef("page-protocol", "%s: actions.%s.on_error %s is not a business error of its operations", rel, name, code)
			}
		}
	}
}

func (c *Checker) checkPageOperation(rel, where, operation, capability, pageID string) {
	op, ok := c.httpOps[operation]
	if !ok {
		c.rulef("page-protocol", "%s: %s references unknown operation %s", rel, where, operation)
		return
	}
	if capability != "" && op.Service != capability {
		c.rulef("page-protocol", "%s: %s operation %s serves %s, not %s", rel, where, operation, op.Service, capability)
	}
	if !containsString(op.UsedBy, pageID) {
		c.rulef("page-protocol", "%s: %s operation %s does not declare used_by %s", rel, where, operation, pageID)
	}
}

// pageLifecycleIndex 建立 lifecycle 的 states 与动作索引。
func (c *Checker) pageLifecycleIndex() (map[string]bool, map[string]bool, map[string]map[string]bool) {
	ids := map[string]bool{}
	actions := map[string]bool{}
	states := map[string]map[string]bool{}
	schema, err := c.loadSchemaByType("cap.lifecycles")
	if err != nil {
		return ids, actions, states
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		id, _ := doc["id"].(string)
		if id == "" {
			continue
		}
		ids[id] = true
		statesObj, _ := asMap(doc["states"])
		set := map[string]bool{}
		for _, name := range pageLifecycleStateValues(statesObj["values"]) {
			set[name] = true
		}
		states[id] = set
		if _, ok := asMap(doc["create"]); ok {
			actions[id+".create"] = true
		}
		if _, ok := asMap(doc["destroy"]); ok {
			actions[id+".destroy"] = true
		}
		for _, raw := range asList(doc["transitions"]) {
			item, _ := asMap(raw)
			if name, _ := item["name"].(string); name != "" {
				actions[id+".transitions."+name] = true
			}
		}
	}
	return ids, actions, states
}

// pageServiceIndex 建立 cap.services.<file>.<service> 索引。
func (c *Checker) pageServiceIndex() map[string]bool {
	ids := map[string]bool{}
	schema, err := c.loadSchemaByType("cap.services")
	if err != nil {
		return nil
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["services"]) {
			item, _ := asMap(raw)
			if name, _ := item["name"].(string); fileID != "" && name != "" {
				ids[fileID+"."+name] = true
			}
		}
	}
	return ids
}

// pageRouteIndex 建立 feature.routes.* 索引；路由文件路径从 contracts/index.yaml 的 feature.routes 条目读取。
func (c *Checker) pageRouteIndex() map[string]bool {
	ids := map[string]bool{}
	index, err := loadYAML(filepath.Join(c.root, "contracts/index.yaml"))
	if err != nil {
		return nil
	}
	routePath := ""
	for _, raw := range asList(index["entries"]) {
		item, _ := asMap(raw)
		if id, _ := item["id"].(string); id == "feature.routes" {
			routePath, _ = item["path"].(string)
			break
		}
	}
	if routePath == "" {
		return nil
	}
	doc, err := loadYAML(filepath.Join(c.root, "contracts", routePath))
	if err != nil {
		return nil
	}
	for _, raw := range asList(doc["routes"]) {
		item, _ := asMap(raw)
		if id, _ := item["id"].(string); id != "" {
			ids[id] = true
		}
	}
	return ids
}

// checkPageParams 校验 data/actions.calls.params 的 key 与类型来自 service 参数或对象字段。
func (c *Checker) checkPageParams(rel, service string, node map[string]any) {
	params, _ := asMap(node["params"])
	if params == nil {
		return
	}
	fields := c.pageParamTypes[service]
	for key, raw := range params {
		p, _ := asMap(raw)
		fieldType, ok := fields[key]
		if !ok {
			c.rulef("page-params", "%s: %s.%s is not a parameter or field of %s", rel, service, key, service)
			continue
		}
		pageType, _ := p["type"].(string)
		if pageType != "" && fieldType != "" && !c.pageTypeCompatible(pageType, fieldType) {
			c.rulef("page-params", "%s: %s.%s type %s does not match service type %s", rel, service, key, pageType, fieldType)
		}
		if rawEnum, ok := p["enum"]; ok {
			switch v := rawEnum.(type) {
			case string:
				if v == "" {
					c.rulef("page-params", "%s: %s.%s enum must not be empty", rel, service, key)
				}
			case []any:
				if len(v) == 0 {
					c.rulef("page-params", "%s: %s.%s enum list must not be empty", rel, service, key)
				}
				for _, item := range v {
					if s, _ := item.(string); s == "" {
						c.rulef("page-params", "%s: %s.%s enum list items must be non-empty strings", rel, service, key)
						break
					}
				}
			default:
				c.rulef("page-params", "%s: %s.%s enum must be a reference string or string list", rel, service, key)
			}
		}
		if _, hasRequired := p["required"]; hasRequired {
			if _, hasOptional := p["optional"]; hasOptional {
				c.rulef("page-params", "%s: %s.%s must not declare both required and optional", rel, service, key)
			}
		}
	}
}

func (c *Checker) pageTypeCompatible(pageType, serviceType string) bool {
	pbase, pbits, pok := c.pageTypeShape(pageType)
	sbase, sbits, sok := c.pageTypeShape(serviceType)
	if pbase == sbase {
		if pbase == "_types.basics.integer" && pok && sok {
			return pbits == sbits
		}
		return true
	}
	if strings.HasPrefix(sbase, "data.enums.") && pbase == "_types.basics.string" {
		return true
	}
	return false
}

// pageTypeShape 返回页面/服务类型的族名与 integer 位宽；非 integer 时 hasBits=false。
func (c *Checker) pageTypeShape(t string) (base string, bits int, hasBits bool) {
	base = c.pageBaseType(t)
	if base == "_types.basics.integer" {
		if b, ok := c.typeIntegerBits(t); ok {
			return base, b, true
		}
	}
	return base, 0, false
}

func (c *Checker) pageBaseType(t string) string {
	family, variant, ok := contractspec.SplitBasicsRef(t)
	if !ok {
		return t
	}
	if mapped := c.pageTypeFamilies[family]; mapped != "" {
		return "_types.basics." + mapped
	}
	if variant != "" {
		return "_types.basics." + family
	}
	return t
}

// loadPageTypeFamilies 读取 data.types.custom_types 的 type 所属族。
func (c *Checker) loadPageTypeFamilies() map[string]string {
	out := map[string]string{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/data/types.yaml"))
	if err != nil {
		return out
	}
	custom, _ := asMap(doc["custom_types"])
	for name, raw := range custom {
		item, _ := asMap(raw)
		typ, _ := item["type"].(string)
		if family, _, ok := contractspec.SplitBasicsRef(typ); ok {
			out[name] = family
		}
	}
	return out
}

// buildPageParamTypes 建立 service → 参数/对象字段 → 类型索引。
func (c *Checker) buildPageParamTypes() map[string]map[string]string {
	out := map[string]map[string]string{}
	schema, err := c.loadSchemaByType("cap.services")
	if err != nil {
		return out
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID, _ := doc["id"].(string)
		schemas, _ := asMap(doc["schemas"])
		for _, raw := range asList(doc["services"]) {
			item, _ := asMap(raw)
			name, _ := item["name"].(string)
			if name == "" {
				continue
			}
			fields := map[string]string{}
			for _, rawParam := range asList(item["params"]) {
				pm, _ := asMap(rawParam)
				pname, _ := pm["name"].(string)
				if pname == "" || pname == "ctx" {
					continue
				}
				ptype, _ := pm["type"].(string)
				fields[pname] = ptype
				for field, typ := range objectFields(schemas, ptype) {
					if _, exists := fields[field]; !exists {
						fields[field] = typ
					}
				}
			}
			out[fileID+"."+name] = fields
		}
	}
	return out
}

// objectFields 解析 cap.services.<file>.schemas.<Type> 的 properties。
func objectFields(schemas map[string]any, typ string) map[string]string {
	out := map[string]string{}
	parts := strings.Split(typ, ".")
	if len(parts) < 5 || parts[0] != "cap" || parts[1] != "services" || parts[3] != "schemas" {
		return out
	}
	schema, _ := asMap(schemas[parts[4]])
	if schema == nil {
		return out
	}
	for _, raw := range asList(schema["properties"]) {
		p, _ := asMap(raw)
		name, _ := p["name"].(string)
		if name == "" {
			continue
		}
		if s, _ := asMap(p["schema"]); s != nil {
			if t, _ := s["type"].(string); t != "" {
				out[name] = t
			} else if r, _ := s["ref"].(string); r != "" {
				out[name] = r
			}
		}
	}
	return out
}

// checkPageActionTarget 校验 on_success 的导航函数与目标路由。
func (c *Checker) checkPageActionTarget(rel, value string, routeIDs map[string]bool) {
	re := regexp.MustCompile(`^(navigate|close_and_redirect)\((feature\.routes\.[a-z][a-z0-9_]*)\)$`)
	m := re.FindStringSubmatch(value)
	if m == nil {
		c.rulef("page-action-target", "%s: on_success %q must be navigate(feature.routes.*) or close_and_redirect(feature.routes.*)", rel, value)
		return
	}
	if routeIDs != nil && !routeIDs[m[2]] {
		c.rulef("page-action-target", "%s: on_success target %s is not a declared route", rel, m[2])
	}
}

// pageLifecycleID 取页面唯一的状态机上下文，供 state_not 校验。
func pageLifecycleID(doc map[string]any) string {
	found := ""
	var walk func(any)
	walk = func(node any) {
		if found != "" {
			return
		}
		switch v := node.(type) {
		case map[string]any:
			for key, child := range v {
				if key == "enum" || key == "transition" {
					if s, ok := child.(string); ok {
						if id := lifecycleRefID(s); id != "" {
							found = id
							return
						}
					}
				}
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(doc)
	return found
}

// lifecycleRefID 从 cap.lifecycles.<name>[.*] 取 cap.lifecycles.<name>。
func lifecycleRefID(ref string) string {
	parts := strings.Split(ref, ".")
	if len(parts) < 3 || parts[0] != "cap" || parts[1] != "lifecycles" {
		return ""
	}
	return strings.Join(parts[:3], ".")
}

func (c *Checker) checkPageNode(rel string, node any, lifecycleID string, lifecycleIDs, lifecycleActions map[string]bool, lifecycleStates map[string]map[string]bool, serviceIDs map[string]bool, routeIDs map[string]bool) {
	switch v := node.(type) {
	case map[string]any:
		for key, child := range v {
			switch key {
			case "capability":
				if s, ok := child.(string); ok && s != "" {
					if serviceIDs != nil && !serviceIDs[s] {
						c.rulef("page-refs", "%s: unknown capability %s", rel, s)
					}
					c.checkPageParams(rel, s, v)
				}
			case "operation":
				if s, ok := child.(string); ok && s != "" {
					if _, exists := c.httpOps[s]; !exists {
						c.rulef("page-refs", "%s: unknown operation %s", rel, s)
					}
				}
			case "on_success":
				if s, ok := child.(string); ok && s != "" {
					c.checkPageActionTarget(rel, s, routeIDs)
				}
			case "permission":
				if s, ok := child.(string); ok && s != "" && !c.permissionExists(s) {
					c.rulef("page-refs", "%s: unknown permission %s", rel, s)
				}
			case "enum":
				if s, ok := child.(string); ok {
					switch {
					case strings.HasPrefix(s, "cap.lifecycles."):
						c.checkLifecycleStatesRef(rel, s, lifecycleIDs)
					case strings.HasPrefix(s, "data.enums."):
						if !c.enumDeclared(s) {
							c.rulef("page-refs", "%s: unknown enum %s", rel, s)
						}
					default:
						c.rulef("page-refs", "%s: enum %q must be a data.enums.* or cap.lifecycles.* reference", rel, s)
					}
				}
			case "transition":
				if s, ok := child.(string); ok && strings.HasPrefix(s, "cap.lifecycles.") {
					c.checkLifecycleActionRef(rel, s, lifecycleActions)
				}
			case "transitions":
				for _, raw := range asList(child) {
					if s, ok := raw.(string); ok && strings.HasPrefix(s, "cap.lifecycles.") {
						c.checkLifecycleActionRef(rel, s, lifecycleActions)
					}
				}
			case "state_not":
				for _, raw := range asList(child) {
					s, _ := raw.(string)
					if s == "" {
						continue
					}
					if lifecycleID == "" {
						c.rulef("page-refs", "%s: state_not %s has no lifecycle context", rel, s)
						continue
					}
					if !lifecycleStates[lifecycleID][s] {
						c.rulef("page-refs", "%s: unknown state %s of %s", rel, s, lifecycleID)
					}
				}
			}
			c.checkPageNode(rel, child, lifecycleID, lifecycleIDs, lifecycleActions, lifecycleStates, serviceIDs, routeIDs)
		}
	case []any:
		for _, child := range v {
			c.checkPageNode(rel, child, lifecycleID, lifecycleIDs, lifecycleActions, lifecycleStates, serviceIDs, routeIDs)
		}
	}
}

func pageLifecycleStateValues(raw any) []string {
	var out []string
	for _, item := range asList(raw) {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
			continue
		}
		if m, ok := asMap(item); ok {
			if v, _ := m["value"].(string); v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

func (c *Checker) checkLifecycleStatesRef(rel, ref string, lifecycleIDs map[string]bool) {
	parts := strings.Split(ref, ".")
	lifecycleID := strings.Join(parts[:3], ".")
	if !lifecycleIDs[lifecycleID] {
		c.rulef("page-refs", "%s: unknown lifecycle %s", rel, lifecycleID)
		return
	}
	switch {
	case len(parts) == 3:
	case len(parts) == 4 && parts[3] == "states":
	case len(parts) == 5 && parts[3] == "states" && parts[4] == "values":
	default:
		c.rulef("page-refs", "%s: invalid lifecycle states reference %s", rel, ref)
	}
}

func (c *Checker) checkLifecycleActionRef(rel, ref string, lifecycleActions map[string]bool) {
	if !lifecycleActions[ref] {
		c.rulef("page-refs", "%s: unknown lifecycle action %s", rel, ref)
	}
}

// analyticsEventNames 返回 platform.analytics.events 声明的全部事件名。
func (c *Checker) analyticsEventNames() map[string]bool {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/analytics/events.yaml"))
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, raw := range asList(doc["events"]) {
		item, _ := asMap(raw)
		if name, _ := item["name"].(string); name != "" {
			out[name] = true
		}
	}
	return out
}

// checkPageAnalytics 校验页面埋点引用已声明的事件名。
func (c *Checker) checkPageAnalytics(rel string, doc map[string]any, eventNames map[string]bool) {
	analytics, _ := asMap(doc["analytics"])
	if analytics == nil || eventNames == nil {
		return
	}
	if name, _ := analytics["page_view"].(string); name != "" && !eventNames[name] {
		c.rulef("page-refs", "%s: unknown analytics event %s", rel, name)
	}
	actions, _ := asMap(analytics["actions"])
	pageActions, _ := asMap(doc["actions"])
	for key, raw := range actions {
		name, _ := raw.(string)
		if name != "" && !eventNames[name] {
			c.rulef("page-refs", "%s: analytics.actions.%s references unknown event %s", rel, key, name)
		}
		if _, ok := pageActions[key]; !ok {
			c.rulef("page-refs", "%s: analytics.actions.%s is not a page action", rel, key)
		}
	}
}

// checkPageRouteBindings 校验 page.route 与 route.page 互指。
func (c *Checker) checkPageRouteBindings() {
	routePages := map[string]string{}
	routesDoc, err := loadYAML(filepath.Join(c.root, "contracts/features/routes.yaml"))
	if err == nil {
		for _, raw := range asList(routesDoc["routes"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			page, _ := item["page"].(string)
			if id != "" && page != "" {
				routePages[id] = page
			}
		}
	}
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		return
	}
	pages := map[string]string{}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		rel := relPath(c.root, file)
		id, _ := doc["id"].(string)
		route, _ := doc["route"].(string)
		if id == "" {
			continue
		}
		pages[id] = route
		if route == "" {
			continue
		}
		if target, ok := routePages[route]; ok && target != id {
			c.rulef("page-refs", "%s: route %s points to page %s, not %s", rel, route, target, id)
		}
	}
	for route, page := range routePages {
		if target, ok := pages[page]; ok && target != route {
			c.rulef("route-structure", "contracts/features/routes.yaml: route %s points to page %s whose route is %q", route, page, target)
		}
	}
}
