// scenario.go 校验 scenario.http / scenario.pages：kind 绑定、响应、持久数据与页面断言。
package check

import (
	"fmt"
	"path/filepath"
	"strings"
)

func (c *Checker) checkScenarioContracts() {
	c.checkHTTPScenarios()
	c.checkPageScenarios()
}

func (c *Checker) checkHTTPScenarios() {
	schema, err := c.loadSchemaByType("scenario.http")
	if err != nil {
		c.rulef("schema.load", "load scenario.http schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	roles := c.roleIDs()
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
		if want := schema.Targets.FileID(filepath.Base(file)); doc["id"] != want {
			c.rulef("scenario-structure", "%s: id %q must be %q", rel, doc["id"], want)
		}
		names := map[string]bool{}
		for i, raw := range asList(doc["scenarios"]) {
			sc, _ := asMap(raw)
			name, _ := sc["name"].(string)
			where := fmt.Sprintf("%s.scenarios[%d]", rel, i)
			if name != "" && names[name] {
				c.rulef("scenario-structure", "%s: duplicate scenario name %s", where, name)
			}
			names[name] = true
			c.checkHTTPScenarioItem(where, sc, roles)
		}
	}
}

// checkHTTPScenarioItem 校验单条 HTTP 场景的 kind、operation、响应与表覆盖。
func (c *Checker) checkHTTPScenarioItem(where string, sc map[string]any, roles map[string]bool) {
	flowID, _ := sc["flow"].(string)
	if flowID == "" {
		c.rulef("scenario-refs", "%s: flow is required", where)
	} else if !c.flowIDs[flowID] {
		c.rulef("scenario-refs", "%s: unknown flow %s", where, flowID)
	}
	actor, _ := asMap(sc["actor"])
	if role, _ := actor["role"].(string); role != "" && !roles[role] {
		c.rulef("scenario-refs", "%s: unknown role %s", where, role)
	}
	for _, raw := range asList(actor["permissions"]) {
		permission, _ := raw.(string)
		if permission != "" && !c.permissionExists(permission) {
			c.rulef("scenario-refs", "%s: unknown permission %s", where, permission)
		}
	}
	steps := asList(sc["steps"])
	if len(steps) == 0 {
		c.rulef("scenario-structure", "%s: steps must not be empty", where)
		return
	}
	stepIDs := map[string]bool{}
	allTargets := map[string]bool{}
	allWrites := map[string]bool{}
	for _, raw := range steps {
		step, _ := asMap(raw)
		opID, _ := step["operation"].(string)
		op, ok := c.httpOps[opID]
		if !ok {
			continue
		}
		targets, writes := c.scenarioTables(c.serviceQueryClosure[op.Service])
		for table := range targets {
			allTargets[table] = true
		}
		for table := range writes {
			allWrites[table] = true
		}
	}
	given, _ := asMap(sc["given"])
	givenDB, _ := asMap(given["db"])
	covered := map[string]bool{}
	for table, rawRows := range givenDB {
		covered[table] = true
		if !allTargets[table] {
			c.rulef("scenario-db", "%s: given.db table %s is not in the service chain of %s", where, table, flowID)
		}
		for _, msg := range c.scenarioRowErrors(where, "given.db."+table, table, rawRows, false) {
			c.rulef("scenario-db", "%s", msg)
		}
	}
	for _, raw := range steps {
		step, _ := asMap(raw)
		sid, _ := step["id"].(string)
		whereStep := where + ".steps." + sid
		if sid == "" {
			c.rulef("scenario-structure", "%s: step id is required", where)
		} else if stepIDs[sid] {
			c.rulef("scenario-structure", "%s: duplicate step id %s", where, sid)
		}
		stepIDs[sid] = true
		kind, _ := step["kind"].(string)
		opID, _ := step["operation"].(string)
		op, ok := c.httpOps[opID]
		if flowID != "" && !c.flowKinds[flowID][kind] {
			c.rulef("scenario-refs", "%s: kind %s is not declared in flow %s", whereStep, kind, flowID)
		}
		if !ok {
			c.rulef("scenario-refs", "%s: unknown operation %s", whereStep, opID)
			continue
		}
		if flowID != "" && c.flowKinds[flowID][kind] && !c.flowKindAPIs[flowID][kind][opID] {
			c.rulef("scenario-refs", "%s: operation %s is not in kind %s", whereStep, opID, kind)
		}
		for _, rawRule := range asList(step["rules"]) {
			ruleID, _ := rawRule.(string)
			if ruleID != "" && flowID != "" && !c.flowKindRules[flowID][kind][ruleID] {
				c.rulef("scenario-refs", "%s: rule %s is not declared in kind %s", whereStep, ruleID, kind)
			}
		}
		when, _ := asMap(step["when"])
		routeParams := pathTemplateParams(op.Path)
		pathValues, _ := asMap(when["path"])
		for key := range routeParams {
			if _, ok := pathValues[key]; !ok {
				c.rulef("scenario-refs", "%s: when.path missing route parameter %s", whereStep, key)
			}
		}
		for key := range pathValues {
			if !routeParams[key] {
				c.rulef("scenario-refs", "%s: when.path.%s is not a route parameter of %s", whereStep, key, opID)
			}
		}
		queryValues, _ := asMap(when["query"])
		for key := range queryValues {
			if !op.Query[key] {
				c.rulef("scenario-refs", "%s: when.query.%s is not a query parameter of %s", whereStep, key, opID)
			}
		}
		for key := range op.RequiredQuery {
			if _, ok := queryValues[key]; !ok {
				c.rulef("scenario-refs", "%s: when.query missing required parameter %s", whereStep, key)
			}
		}
		then, _ := asMap(step["then"])
		response, _ := asMap(then["response"])
		status, ok := toInt(response["status"])
		if !ok {
			c.rulef("scenario-refs", "%s: then.response.status required", whereStep)
		} else if !op.Statuses[status] {
			c.rulef("scenario-refs", "%s: status %d is not an effective response of %s", whereStep, status, opID)
		} else {
			for _, path := range stringList(response["ignore_fields"]) {
				if msg := c.ignoreFieldError(op.ResponseTypes[status], path); msg != "" {
					c.rulef("scenario-refs", "%s: ignore_fields.%s %s", whereStep, path, msg)
				}
			}
		}
		for _, rawEvent := range asList(then["events"]) {
			event, _ := rawEvent.(string)
			if event != "" {
				if _, ok := c.eventPayloads[event]; !ok {
					c.rulef("scenario-refs", "%s: unknown event %s", whereStep, event)
				}
			}
		}
		db, _ := asMap(then["db"])
		if unchanged, _ := db["unchanged"].(string); unchanged != "strict" {
			c.rulef("scenario-structure", "%s: then.db.unchanged must be strict", whereStep)
		}
		_, writes := c.scenarioTables(c.serviceQueryClosure[op.Service])
		for _, msg := range c.scenarioIgnoreErrors(whereStep, db, writes) {
			c.rulef("scenario-db", "%s", msg)
		}
		for _, key := range []string{"added", "changed", "removed"} {
			rowsByTable, _ := asMap(db[key])
			for table, rawRows := range rowsByTable {
				covered[table] = true
				if !writes[table] {
					c.rulef("scenario-db", "%s: then.db.%s table %s is not written by %s", whereStep, key, table, opID)
				}
				for _, msg := range c.scenarioRowErrors(whereStep, "then.db."+key+"."+table, table, rawRows, key == "changed") {
					c.rulef("scenario-db", "%s", msg)
				}
			}
		}
	}
	for table := range allTargets {
		if !covered[table] {
			c.rulef("scenario-db", "%s: table %s is in the flow service chain but not covered by given/then", where, table)
		}
	}
}

func (c *Checker) checkPageScenarios() {
	schema, err := c.loadSchemaByType("scenario.pages")
	if err != nil {
		c.rulef("schema.load", "load scenario.pages schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	roles := c.roleIDs()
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
		if want := schema.Targets.FileID(filepath.Base(file)); doc["id"] != want {
			c.rulef("page-scenario-structure", "%s: id %q must be %q", rel, doc["id"], want)
		}
		names := map[string]bool{}
		for i, raw := range asList(doc["scenarios"]) {
			sc, _ := asMap(raw)
			name, _ := sc["name"].(string)
			where := fmt.Sprintf("%s.scenarios[%d]", rel, i)
			if name != "" && names[name] {
				c.rulef("page-scenario-structure", "%s: duplicate scenario name %s", where, name)
			}
			names[name] = true
			c.checkPageScenarioItem(where, sc, roles)
		}
	}
}

// checkPageScenarioItem 校验单条页面场景的 kind/action、页面断言与表覆盖。
func (c *Checker) checkPageScenarioItem(where string, sc map[string]any, roles map[string]bool) {
	flowID, _ := sc["flow"].(string)
	if flowID == "" {
		c.rulef("page-scenario-refs", "%s: flow is required", where)
	} else if !c.flowIDs[flowID] {
		c.rulef("page-scenario-refs", "%s: unknown flow %s", where, flowID)
	}
	actor, _ := asMap(sc["actor"])
	if role, _ := actor["role"].(string); role != "" && !roles[role] {
		c.rulef("page-scenario-refs", "%s: unknown role %s", where, role)
	}
	for _, raw := range asList(actor["permissions"]) {
		permission, _ := raw.(string)
		if permission != "" && !c.permissionExists(permission) {
			c.rulef("page-scenario-refs", "%s: unknown permission %s", where, permission)
		}
	}
	steps := asList(sc["steps"])
	if len(steps) == 0 {
		c.rulef("page-scenario-structure", "%s: steps must not be empty", where)
		return
	}
	stepIDs := map[string]bool{}
	allTargets := map[string]bool{}
	for _, raw := range steps {
		step, _ := asMap(raw)
		pageID, _ := step["page"].(string)
		page := c.pages[pageID]
		if page == nil {
			continue
		}
		action, _ := step["action"].(string)
		info, ok := page.Actions[action]
		if !ok {
			continue
		}
		for _, call := range info.Calls {
			targets, _ := c.scenarioTables(c.serviceQueryClosure[call.Capability])
			for table := range targets {
				allTargets[table] = true
			}
		}
	}
	given, _ := asMap(sc["given"])
	givenDB, _ := asMap(given["db"])
	covered := map[string]bool{}
	for table, rawRows := range givenDB {
		covered[table] = true
		if !allTargets[table] {
			c.rulef("page-scenario-db", "%s: given.db table %s is not in the action service chain of %s", where, table, flowID)
		}
		for _, msg := range c.scenarioRowErrors(where, "given.db."+table, table, rawRows, false) {
			c.rulef("page-scenario-db", "%s", msg)
		}
	}
	for _, raw := range steps {
		step, _ := asMap(raw)
		sid, _ := step["id"].(string)
		whereStep := where + ".steps." + sid
		if sid == "" {
			c.rulef("page-scenario-structure", "%s: step id is required", where)
		} else if stepIDs[sid] {
			c.rulef("page-scenario-structure", "%s: duplicate step id %s", where, sid)
		}
		stepIDs[sid] = true
		kind, _ := step["kind"].(string)
		pageID, _ := step["page"].(string)
		action, _ := step["action"].(string)
		page := c.pages[pageID]
		if flowID != "" && !c.flowKinds[flowID][kind] {
			c.rulef("page-scenario-refs", "%s: kind %s is not declared in flow %s", whereStep, kind, flowID)
		}
		if page == nil {
			c.rulef("page-scenario-refs", "%s: unknown page %s", whereStep, pageID)
			continue
		}
		if _, ok := page.Actions[action]; !ok {
			c.rulef("page-scenario-refs", "%s: action %s is not declared on page %s", whereStep, action, pageID)
		}
		if flowID != "" && c.flowKinds[flowID][kind] && !c.flowKindActions[flowID][pageID][action] {
			c.rulef("page-scenario-refs", "%s: page action %s.%s is not a ui trigger of kind %s", whereStep, pageID, action, kind)
		}
		owner := c.pageActionOwners[pageID+"."+action]
		if owner != "" && owner != flowID+"."+kind {
			c.rulef("page-scenario-refs", "%s: page action %s.%s belongs to %s, not %s.%s", whereStep, pageID, action, owner, flowID, kind)
		}
		for _, rawRule := range asList(step["rules"]) {
			ruleID, _ := rawRule.(string)
			if ruleID != "" && flowID != "" && !c.flowKindRules[flowID][kind][ruleID] {
				c.rulef("page-scenario-refs", "%s: rule %s is not declared in kind %s", whereStep, ruleID, kind)
			}
		}
		for key := range asMapValue(step["input"]) {
			if !page.Fields[key] {
				c.rulef("page-scenario-refs", "%s: input %s is not a field of page %s", whereStep, key, pageID)
			}
		}
		actionInfo := page.Actions[action]
		stepWrites := map[string]bool{}
		for _, call := range actionInfo.Calls {
			_, writes := c.scenarioTables(c.serviceQueryClosure[call.Capability])
			for table := range writes {
				stepWrites[table] = true
			}
		}
		then, _ := asMap(step["then"])
		db, _ := asMap(then["db"])
		for _, msg := range c.scenarioIgnoreErrors(whereStep, db, stepWrites) {
			c.rulef("page-scenario-db", "%s", msg)
		}
		for _, key := range []string{"added", "changed", "removed"} {
			rowsByTable, _ := asMap(db[key])
			for table := range rowsByTable {
				if !stepWrites[table] {
					c.rulef("page-scenario-db", "%s: then.db.%s table %s is not written by any action call", whereStep, key, table)
				}
			}
		}
		routeParams := pathParams(page.Route, c.routePaths)
		pathParamsDecl := asMapValue(step["path_params"])
		for key := range routeParams {
			if _, ok := pathParamsDecl[key]; !ok {
				c.rulef("page-scenario-refs", "%s: path_params missing route parameter %s", whereStep, key)
			}
		}
		for key := range pathParamsDecl {
			if !routeParams[key] {
				c.rulef("page-scenario-refs", "%s: path_params.%s is not a route parameter of %s", whereStep, key, page.Route)
			}
		}
		row, hasRow := asMap(step["row"])
		rowParams := sourceLeafSet(actionInfo, "row")
		if len(rowParams) > 0 && !hasRow {
			c.rulef("page-scenario-refs", "%s: action %s reads row.* but step.row is missing", whereStep, action)
		}
		if hasRow {
			if len(rowParams) == 0 {
				c.rulef("page-scenario-refs", "%s: step.row is only allowed for actions reading row.*", whereStep)
			}
			tableID := stringValue(row["table"])
			el, ok := page.Elements[tableID]
			if !ok || el.Kind != "table" {
				c.rulef("page-scenario-refs", "%s: row.table %s is not a table element of %s", whereStep, tableID, pageID)
			} else if data, ok := page.Data[el.Data]; ok {
				allowed := c.serviceResponseFields(data.Capability)
				for key := range asMapValue(row["key"]) {
					if len(allowed) > 0 {
						if _, ok := allowed[key]; !ok {
							c.rulef("page-scenario-refs", "%s: row.key %s is not returned by %s", whereStep, key, data.Capability)
						}
					}
				}
			}
		}
		if route, _ := then["route"].(string); route != "" && !c.routeExists(route) {
			c.rulef("page-scenario-refs", "%s: unknown route %s", whereStep, route)
		}
		if state, _ := then["state"].(string); state != "" && !page.ViewStates[state] {
			c.rulef("page-scenario-refs", "%s: state %s is not a view_state of %s", whereStep, state, pageID)
		}
		for _, rawVisible := range asList(then["visible"]) {
			id, _ := rawVisible.(string)
			if id != "" && page.Elements[id].ID == "" {
				c.rulef("page-scenario-refs", "%s: visible element %s is not in page %s layout", whereStep, id, pageID)
			}
		}
		for _, rawHidden := range asList(then["hidden"]) {
			id, _ := rawHidden.(string)
			if id != "" && page.Elements[id].ID == "" {
				c.rulef("page-scenario-refs", "%s: hidden element %s is not in page %s layout", whereStep, id, pageID)
			}
		}
		for _, rawEvent := range asList(then["events"]) {
			event, _ := rawEvent.(string)
			if event != "" {
				if _, ok := c.eventPayloads[event]; !ok {
					c.rulef("page-scenario-refs", "%s: unknown event %s", whereStep, event)
				}
			}
		}
		if unchanged, _ := db["unchanged"].(string); unchanged != "strict" {
			c.rulef("page-scenario-structure", "%s: then.db.unchanged must be strict", whereStep)
		}
		for _, key := range []string{"added", "changed", "removed"} {
			rowsByTable, _ := asMap(db[key])
			for table, rawRows := range rowsByTable {
				covered[table] = true
				if !stepWrites[table] {
					c.rulef("page-scenario-db", "%s: then.db.%s table %s is not written by action %s.%s", whereStep, key, table, pageID, action)
				}
				for _, msg := range c.scenarioRowErrors(whereStep, "then.db."+key+"."+table, table, rawRows, key == "changed") {
					c.rulef("page-scenario-db", "%s", msg)
				}
			}
		}
	}
	for table := range allTargets {
		if !covered[table] {
			c.rulef("page-scenario-db", "%s: table %s is in the action service chain but not covered by given/then", where, table)
		}
	}
}

// scenarioTables 返回 service 查询闭包涉及的表与写表。
func (c *Checker) scenarioTables(queries map[string]bool) (targets, writes map[string]bool) {
	targets = map[string]bool{}
	writes = map[string]bool{}
	for qid := range queries {
		q := c.queries[qid]
		if q == nil {
			continue
		}
		for _, table := range q.Targets {
			targets[table] = true
		}
		for _, table := range q.Writes {
			writes[table] = true
		}
	}
	return targets, writes
}

// scenarioRowErrors 校验行对象只使用表列；changed 行必须含 key/set。
func (c *Checker) scenarioRowErrors(where, path, table string, rawRows any, changed bool) []string {
	var errs []string
	rows, ok := rawRows.([]any)
	if !ok {
		return append(errs, fmt.Sprintf("%s: %s must be a list", where, path))
	}
	columns := c.tableColumns[table]
	for i, rawRow := range rows {
		row, ok := asMap(rawRow)
		if !ok {
			errs = append(errs, fmt.Sprintf("%s: %s[%d] must be an object", where, path, i))
			continue
		}
		if changed {
			key, _ := asMap(row["key"])
			set, _ := asMap(row["set"])
			if len(key) == 0 || len(set) == 0 {
				errs = append(errs, fmt.Sprintf("%s: %s[%d] requires non-empty key and set", where, path, i))
				continue
			}
			errs = append(errs, c.scenarioColumnErrors(where, path, table, key, columns, i)...)
			errs = append(errs, c.scenarioColumnErrors(where, path, table, set, columns, i)...)
			continue
		}
		errs = append(errs, c.scenarioColumnErrors(where, path, table, row, columns, i)...)
	}
	return errs
}

func (c *Checker) scenarioColumnErrors(where, path, table string, row map[string]any, columns map[string]columnMeta, index int) []string {
	if columns == nil {
		return nil
	}
	var errs []string
	for name := range row {
		if _, ok := columns[name]; !ok {
			errs = append(errs, fmt.Sprintf("%s: %s[%d] uses unknown column %s.%s", where, path, index, table, name))
		}
	}
	return errs
}

// ignoreFieldError 校验响应忽略路径：必须从 data 开始，且末端字段在响应 schema 中 read_only。
func (c *Checker) ignoreFieldError(bodyType, path string) string {
	if !match(`^data(\.[a-z][a-z0-9_]*)+$`, path) {
		return "must match data.<field>[.<field>...]"
	}
	if bodyType == "" {
		return "requires a JSON response body type"
	}
	typ := bodyType
	segments := strings.Split(strings.TrimPrefix(path, "data."), ".")
	for i, segment := range segments {
		def := c.methodTypeDefs[typ]
		if def == nil {
			return fmt.Sprintf("cannot resolve response schema %s", typ)
		}
		var property map[string]any
		for _, rawProperty := range asList(def["properties"]) {
			prop, _ := asMap(rawProperty)
			if name, _ := prop["name"].(string); name == segment {
				property = prop
				break
			}
		}
		if property == nil {
			return fmt.Sprintf("field %s is not declared in %s", segment, typ)
		}
		if i == len(segments)-1 {
			if readOnly, _ := property["read_only"].(bool); !readOnly {
				return fmt.Sprintf("field %s must be read_only", segment)
			}
			return ""
		}
		schema, _ := asMap(property["schema"])
		if _, ok := asMap(schema["items"]); ok || stringValue(schema["kind"]) == "_types.schemas.array" {
			return fmt.Sprintf("field %s is an array; array paths are not supported", segment)
		}
		next := stringValue(schema["type"])
		if next == "" {
			next = stringValue(schema["ref"])
		}
		if next == "" {
			return fmt.Sprintf("field %s has no nested schema type", segment)
		}
		typ = next
	}
	return ""
}

// roleIDs 读取 platform.security.roles 的 code 集合。
func (c *Checker) roleIDs() map[string]bool {
	out := map[string]bool{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/security/roles.yaml"))
	if err != nil {
		return out
	}
	for _, raw := range asList(doc["roles"]) {
		item, _ := asMap(raw)
		if code, _ := item["code"].(string); code != "" {
			out["platform.security.roles."+code] = true
		}
	}
	return out
}

// routeExists 判断 feature.routes.* 是否存在。
func (c *Checker) routeExists(routeID string) bool {
	return c.routeIDSet[routeID]
}

// scenarioIgnoreErrors 校验 then.db.ignore_columns：只允许本步骤写入的 secret 列，
// 且 expected added/changed 中不得重复声明被忽略的列。
func (c *Checker) scenarioIgnoreErrors(where string, db map[string]any, writes map[string]bool) []string {
	var errs []string
	ignore, _ := asMap(db["ignore_columns"])
	if len(ignore) == 0 {
		return errs
	}
	added, _ := asMap(db["added"])
	changed, _ := asMap(db["changed"])
	for table, rawColumns := range ignore {
		columns := stringList(rawColumns)
		if len(columns) == 0 {
			errs = append(errs, fmt.Sprintf("%s: ignore_columns.%s must not be empty", where, table))
			continue
		}
		if !writes[table] {
			errs = append(errs, fmt.Sprintf("%s: ignore_columns table %s is not written by this step", where, table))
		}
		_, inAdded := added[table]
		_, inChanged := changed[table]
		if !inAdded && !inChanged {
			errs = append(errs, fmt.Sprintf("%s: ignore_columns.%s is only allowed with added or changed rows", where, table))
		}
		if len(asList(added[table])) == 0 && len(asList(changed[table])) == 0 {
			errs = append(errs, fmt.Sprintf("%s: ignore_columns.%s requires at least one added or changed row", where, table))
		}
		ignored := map[string]bool{}
		for _, column := range columns {
			meta, ok := c.tableColumns[table][column]
			if !ok {
				errs = append(errs, fmt.Sprintf("%s: ignore_columns.%s uses unknown column %s", where, table, column))
				continue
			}
			if meta.sensitivity != "secret" {
				errs = append(errs, fmt.Sprintf("%s: ignore_columns.%s.%s must be a secret column", where, table, column))
				continue
			}
			if meta.primaryKey {
				errs = append(errs, fmt.Sprintf("%s: ignore_columns.%s.%s must not be a primary key", where, table, column))
				continue
			}
			ignored[column] = true
		}
		for index, rawRow := range asList(added[table]) {
			row, _ := asMap(rawRow)
			for column := range ignored {
				if _, ok := row[column]; ok {
					errs = append(errs, fmt.Sprintf("%s: then.db.added.%s[%d] must omit ignored column %s", where, table, index, column))
				}
			}
		}
		for index, rawRow := range asList(changed[table]) {
			row, _ := asMap(rawRow)
			set, _ := asMap(row["set"])
			key, _ := asMap(row["key"])
			for column := range ignored {
				if _, ok := key[column]; ok {
					errs = append(errs, fmt.Sprintf("%s: then.db.changed.%s[%d].key must not use ignored column %s", where, table, index, column))
				}
				if _, ok := set[column]; ok {
					errs = append(errs, fmt.Sprintf("%s: then.db.changed.%s[%d].set must omit ignored column %s", where, table, index, column))
				}
			}
		}
	}
	return errs
}

// pathParams 返回 route path 中的 :param 集合。
func pathParams(routeID string, paths map[string]string) map[string]bool {
	return pathTemplateParams(paths[routeID])
}
