// scenario.go 校验三层验收场景：
//
//	scenario.tables          query 入参 → 返回 → 表数据
//	scenario.protocols.http  operation → 响应 → 表数据（引用 tables）
//	scenario.pages           页面动作 → 页面状态/数据 → 表数据（引用 protocols）
package check

import (
	"fmt"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"path/filepath"
	"strings"
)

// tableCaseInfo 是 scenario.tables 的解析摘要，供协议层引用。
type tableCaseInfo struct {
	Query   string
	Targets map[string]bool
	Writes  map[string]bool
}

func (c *Checker) checkScenarioContracts() {
	c.checkTableScenarios()
	c.checkProtocolScenarios()
	c.checkPageScenarios()
}

func (c *Checker) checkTableScenarios() {
	schema, err := c.loadSchemaByType("scenario.tables")
	if err != nil {
		c.rulef("schema.load", "load scenario.tables schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	c.tableCases = map[string]tableCaseInfo{}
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
		fileID, _ := doc["id"].(string)
		if want := schema.Targets.FileID(filepath.Base(file)); fileID != want {
			c.rulef("table-scenario-structure", "%s: id %q must be %q", rel, fileID, want)
		}
		names := map[string]bool{}
		for i, raw := range asList(doc["scenarios"]) {
			sc, _ := asMap(raw)
			name, _ := sc["id"].(string)
			where := fmt.Sprintf("%s.scenarios[%d]", rel, i)
			if name != "" && names[name] {
				c.rulef("table-scenario-structure", "%s: duplicate scenario name %s", where, name)
			}
			names[name] = true
			c.checkTableScenarioItem(where, contractid.ScenarioID(fileID, name), sc)
		}
	}
}

func (c *Checker) checkTableScenarioItem(where, caseID string, sc map[string]any) {
	if c.tableCases == nil {
		c.tableCases = map[string]tableCaseInfo{}
	}
	queryID, _ := sc["query"].(string)
	q := c.queries[queryID]
	if q == nil {
		c.rulef("table-scenario-refs", "%s: unknown query %s", where, queryID)
		return
	}
	dimension, _ := sc["dimension"].(string)
	input := asMapValue(sc["input"])
	params := map[string]queryParam{}
	for _, p := range q.Params {
		if p.Name != "ctx" {
			params[p.Name] = p
		}
	}
	for key := range input {
		if _, ok := params[key]; !ok {
			c.rulef("table-scenario-refs", "%s: input.%s is not a query parameter of %s", where, key, queryID)
		}
	}
	for name, p := range params {
		if p.Nullable || p.HasDefault {
			continue
		}
		if _, ok := input[name]; !ok {
			c.rulef("table-scenario-refs", "%s: input missing required parameter %s", where, name)
		}
	}
	expect, _ := asMap(sc["expect"])
	code := stringValue(expect["error"])
	errorSet := c.queryErrorSet(q)
	if code != "" && !errorSet[code] {
		c.rulef("table-scenario-refs", "%s: expect.error %s is not declared by %s", where, code, queryID)
	}
	if dimension == "positive" && code != "" {
		c.rulef("table-scenario-dimension", "%s: positive scenario must not declare expect.error", where)
	}
	if dimension == "negative" && code == "" {
		c.rulef("table-scenario-dimension", "%s: negative scenario requires expect.error", where)
	}
	returns := asMapValue(expect["returns"])
	if dimension == "positive" {
		for _, r := range q.Returns {
			if r.Name == "err" {
				continue
			}
			if _, ok := returns[r.Name]; !ok {
				c.rulef("table-scenario-returns", "%s: positive scenario must assert return %s", where, r.Name)
			}
		}
	} else if dimension == "negative" && len(returns) > 0 {
		c.rulef("table-scenario-returns", "%s: negative scenario must not declare expect.returns", where)
	}
	c.checkTableReturns(where, q, returns)
	targets := setOf(q.Targets)
	writes := setOf(q.Writes)
	given, _ := asMap(sc["given"])
	givenDB := asMapValue(given["db"])
	covered := map[string]bool{}
	for rawTable, rawRows := range givenDB {
		table := c.resolveTableID(rawTable)
		if len(asList(rawRows)) > 0 {
			covered[table] = true
		}
		if !targets[table] {
			c.rulef("table-scenario-db", "%s: given.db table %s is not read or written by %s", where, table, queryID)
		}
		for _, msg := range c.scenarioRowErrors(where, "given.db."+rawTable, table, rawRows, false) {
			c.rulef("table-scenario-db", "%s", msg)
		}
	}
	db, _ := asMap(expect["db"])
	if stringValue(db["unchanged"]) != "strict" {
		c.rulef("table-scenario-structure", "%s: expect.db.unchanged must be strict", where)
	}
	for _, msg := range c.scenarioIgnoreErrors(where, db, writes) {
		c.rulef("table-scenario-db", "%s", msg)
	}
	for _, key := range []string{"added", "changed", "removed"} {
		rowsByTable := asMapValue(db[key])
		for rawTable, rawRows := range rowsByTable {
			table := c.resolveTableID(rawTable)
			covered[table] = true
			if !writes[table] {
				c.rulef("table-scenario-db", "%s: expect.db.%s table %s is not written by %s", where, key, table, queryID)
			}
			for _, msg := range c.scenarioRowErrors(where, "expect.db."+key+"."+rawTable, table, rawRows, key == "changed") {
				c.rulef("table-scenario-db", "%s", msg)
			}
		}
	}
	for table := range targets {
		if !covered[table] {
			c.rulef("table-scenario-db", "%s: table %s is read by %s but not covered by given/expect", where, table, queryID)
		}
	}
	if dimension == "negative" {
		for _, key := range []string{"added", "changed", "removed"} {
			if len(asMapValue(db[key])) > 0 {
				c.rulef("table-scenario-dimension", "%s: negative scenario must not declare expect.db.%s", where, key)
			}
		}
	}
	c.tableCases[caseID] = tableCaseInfo{Query: queryID, Targets: targets, Writes: writes}
}

// checkTableReturns 校验 expect.returns 的 key 是 query 返回名，entity 值按实体字段校验。
func (c *Checker) checkTableReturns(where string, q *queryInfo, returns map[string]any) {
	if len(returns) == 0 {
		return
	}
	byName := map[string]queryReturn{}
	for _, r := range q.Returns {
		byName[r.Name] = r
	}
	for name, value := range returns {
		r, ok := byName[name]
		if !ok {
			c.rulef("table-scenario-refs", "%s: expect.returns.%s is not a return of %s", where, name, q.ID)
			continue
		}
		switch r.Kind {
		case "entity":
			entity := c.entities[r.Entity]
			if entity == nil {
				continue
			}
			allowed := map[string]bool{}
			for _, field := range entity.Fields {
				jsonName := field.JSONName
				if jsonName == "" {
					jsonName = snakeCase(field.Name)
				}
				allowed[jsonName] = true
			}
			if r.List {
				rows, _ := value.([]any)
				for i, raw := range rows {
					row, _ := asMap(raw)
					for key := range row {
						if !allowed[key] {
							c.rulef("table-scenario-refs", "%s: expect.returns.%s[%d] uses unknown entity field %s", where, name, i, key)
						}
					}
				}
				continue
			}
			row, _ := asMap(value)
			for key := range row {
				if !allowed[key] {
					c.rulef("table-scenario-refs", "%s: expect.returns.%s uses unknown entity field %s", where, name, key)
				}
			}
		case "affected_rows":
			if _, ok := toInt(value); !ok {
				c.rulef("table-scenario-refs", "%s: expect.returns.%s must be an integer affected_rows value", where, name)
			}
		}
	}
}

func (c *Checker) checkProtocolScenarios() {
	schema, err := c.loadSchemaByType("scenario.protocols.http")
	if err != nil {
		c.rulef("schema.load", "load scenario.protocols.http schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	c.protocolCases = map[string]map[string]bool{}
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
		fileID, _ := doc["id"].(string)
		if want := schema.Targets.FileID(filepath.Base(file)); fileID != want {
			c.rulef("protocol-scenario-structure", "%s: id %q must be %q", rel, fileID, want)
		}
		names := map[string]bool{}
		for i, raw := range asList(doc["scenarios"]) {
			sc, _ := asMap(raw)
			name, _ := sc["id"].(string)
			where := fmt.Sprintf("%s.scenarios[%d]", rel, i)
			if name != "" && names[name] {
				c.rulef("protocol-scenario-structure", "%s: duplicate scenario name %s", where, name)
			}
			names[name] = true
			c.checkProtocolScenarioItem(where, contractid.ScenarioID(fileID, name), sc)
		}
	}
}

func (c *Checker) checkProtocolScenarioItem(where, caseID string, sc map[string]any) {
	if c.protocolCases == nil {
		c.protocolCases = map[string]map[string]bool{}
	}
	actor, _ := asMap(sc["actor"])
	for _, raw := range asList(actor["permissions"]) {
		permission, _ := raw.(string)
		if permission != "" && !c.permissionExists(permission) {
			c.rulef("protocol-scenario-refs", "%s: unknown permission %s", where, permission)
		}
	}
	steps := asList(sc["steps"])
	if len(steps) == 0 {
		c.rulef("protocol-scenario-structure", "%s: steps must not be empty", where)
		return
	}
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
	givenDB := asMapValue(given["db"])
	covered := map[string]bool{}
	for rawTable, rawRows := range givenDB {
		table := c.resolveTableID(rawTable)
		covered[table] = true
		if !allTargets[table] {
			c.rulef("protocol-scenario-db", "%s: given.db table %s is not in the service chain of the scenario", where, table)
		}
		for _, msg := range c.scenarioRowErrors(where, "given.db."+rawTable, table, rawRows, false) {
			c.rulef("protocol-scenario-db", "%s", msg)
		}
	}
	stepIDs := map[string]bool{}
	caseOps := map[string]bool{}
	for _, raw := range steps {
		step, _ := asMap(raw)
		sid, _ := step["id"].(string)
		whereStep := where + ".steps." + sid
		if sid == "" {
			c.rulef("protocol-scenario-structure", "%s: step id is required", where)
		} else if stepIDs[sid] {
			c.rulef("protocol-scenario-structure", "%s: duplicate step id %s", where, sid)
		}
		stepIDs[sid] = true
		opID, _ := step["operation"].(string)
		op, ok := c.httpOps[opID]
		if !ok {
			c.rulef("protocol-scenario-refs", "%s: unknown operation %s", whereStep, opID)
			continue
		}
		caseOps[opID] = true
		svcSet := c.serviceClosure(map[string]bool{opID: true})
		for _, ruleID := range stringList(step["rules"]) {
			if !c.ruleIDSet[ruleID] {
				c.rulef("protocol-scenario-refs", "%s: unknown rule %s", whereStep, ruleID)
				continue
			}
			if !c.flowOperationBackendRule(ruleID, opID) {
				c.rulef("protocol-scenario-refs", "%s: rule %s is not in a backend step of operation %s", whereStep, ruleID, opID)
			}
			found := false
			for svc := range svcSet {
				if c.serviceRules[svc][ruleID] {
					found = true
					break
				}
			}
			if !found {
				c.rulef("protocol-scenario-refs", "%s: rule %s is not implemented by any service in the operation call chain", whereStep, ruleID)
			}
		}
		_, writes := c.scenarioTables(c.serviceQueryClosure[op.Service])
		refs := stringList(step["tables"])
		coveredWrites := map[string]bool{}
		for _, ref := range refs {
			tc, ok := c.tableCases[ref]
			if !ok {
				c.rulef("protocol-scenario-tables", "%s: unknown table scenario %s", whereStep, ref)
				continue
			}
			if !c.serviceQueryClosure[op.Service][tc.Query] {
				c.rulef("protocol-scenario-tables", "%s: table scenario %s query %s is not in the operation call chain", whereStep, ref, tc.Query)
			}
			for table := range tc.Writes {
				coveredWrites[table] = true
			}
		}
		for table := range writes {
			if !coveredWrites[table] {
				c.rulef("protocol-scenario-tables", "%s: write table %s is not covered by any referenced table scenario", whereStep, table)
			}
		}
		when, _ := asMap(step["when"])
		routeParams := pathTemplateParams(op.Path)
		pathValues := asMapValue(when["path"])
		for key := range routeParams {
			if _, ok := pathValues[key]; !ok {
				c.rulef("protocol-scenario-refs", "%s: when.path missing route parameter %s", whereStep, key)
			}
		}
		for key := range pathValues {
			if !routeParams[key] {
				c.rulef("protocol-scenario-refs", "%s: when.path.%s is not a route parameter of %s", whereStep, key, opID)
			}
		}
		queryValues := asMapValue(when["query"])
		for key := range queryValues {
			if !op.Query[key] {
				c.rulef("protocol-scenario-refs", "%s: when.query.%s is not a query parameter of %s", whereStep, key, opID)
			}
		}
		for key := range op.RequiredQuery {
			if _, ok := queryValues[key]; !ok {
				c.rulef("protocol-scenario-refs", "%s: when.query missing required parameter %s", whereStep, key)
			}
		}
		then, _ := asMap(step["then"])
		response, _ := asMap(then["response"])
		status, ok := toInt(response["status"])
		if !ok {
			c.rulef("protocol-scenario-refs", "%s: then.response.status required", whereStep)
		} else if !op.Statuses[status] {
			c.rulef("protocol-scenario-refs", "%s: status %d is not an effective response of %s", whereStep, status, opID)
		} else {
			for _, path := range stringList(response["ignore_fields"]) {
				if msg := c.ignoreFieldError(op.ResponseTypes[status], path); msg != "" {
					c.rulef("protocol-scenario-refs", "%s: ignore_fields.%s %s", whereStep, path, msg)
				}
			}
		}
		code := stringValue(then["error"])
		if code != "" {
			short := errorCodeName(code)
			want := c.errorStatus[short]
			switch {
			case !c.wireErrSet[code]:
				c.rulef("protocol-scenario-refs", "%s: then.error %s is not a wire error", whereStep, code)
			case want == 0:
				c.rulef("protocol-scenario-refs", "%s: then.error %s has no status mapping", whereStep, code)
			case status >= 400 && want != status:
				c.rulef("protocol-scenario-refs", "%s: then.error %s maps to status %d, not %d", whereStep, code, want, status)
			}
		}
		dimension := stringValue(step["dimension"])
		if dimension == "positive" {
			if code != "" {
				c.rulef("protocol-scenario-dimension", "%s: positive step must not declare then.error", whereStep)
			}
			if status >= 400 {
				c.rulef("protocol-scenario-dimension", "%s: positive step status %d must be < 400", whereStep, status)
			}
		}
		if dimension == "negative" {
			if code == "" {
				c.rulef("protocol-scenario-dimension", "%s: negative step requires then.error", whereStep)
			}
			if status < 400 {
				c.rulef("protocol-scenario-dimension", "%s: negative step status %d must be >= 400", whereStep, status)
			}
		}
		for _, rawEvent := range asList(then["events"]) {
			event, _ := rawEvent.(string)
			if event != "" {
				if _, ok := c.queuePayloads[event]; !ok {
					c.rulef("protocol-scenario-refs", "%s: unknown message %s", whereStep, event)
				}
			}
		}
		db, _ := asMap(then["db"])
		if stringValue(db["unchanged"]) != "strict" {
			c.rulef("protocol-scenario-structure", "%s: then.db.unchanged must be strict", whereStep)
		}
		for _, msg := range c.scenarioIgnoreErrors(whereStep, db, writes) {
			c.rulef("protocol-scenario-db", "%s", msg)
		}
		for _, key := range []string{"added", "changed", "removed"} {
			rowsByTable := asMapValue(db[key])
			for rawTable, rawRows := range rowsByTable {
				table := c.resolveTableID(rawTable)
				covered[table] = true
				if !writes[table] {
					c.rulef("protocol-scenario-db", "%s: then.db.%s table %s is not written by %s", whereStep, key, table, opID)
				}
				for _, msg := range c.scenarioRowErrors(whereStep, "then.db."+key+"."+rawTable, table, rawRows, key == "changed") {
					c.rulef("protocol-scenario-db", "%s", msg)
				}
			}
		}
	}
	c.checkProtocolScenarioConcurrency(where, steps, sc["concurrency"])
	for table := range allTargets {
		if !covered[table] {
			c.rulef("protocol-scenario-db", "%s: table %s is in the service chain but not covered by given/then", where, table)
		}
	}
	_ = allWrites
	c.protocolCases[caseID] = caseOps
}

func (c *Checker) checkProtocolScenarioConcurrency(where string, steps []any, raw any) {
	ids := stringList(raw)
	if len(ids) == 0 {
		return
	}
	index := map[string]int{}
	for i, rawStep := range steps {
		step, _ := asMap(rawStep)
		index[stringValue(step["id"])] = i
	}
	group := map[string]bool{}
	first, last := -1, -1
	for _, id := range ids {
		i, ok := index[id]
		if !ok {
			c.rulef("protocol-scenario-structure", "%s: concurrency references unknown step %s", where, id)
			continue
		}
		group[id] = true
		if first < 0 || i < first {
			first = i
		}
		if i > last {
			last = i
		}
	}
	if first >= 0 && last-first+1 != len(group) {
		c.rulef("protocol-scenario-structure", "%s: concurrency steps must be contiguous in steps: %v", where, ids)
	}
	for _, rawStep := range steps {
		step, _ := asMap(rawStep)
		id := stringValue(step["id"])
		if !group[id] {
			continue
		}
		then, _ := asMap(step["then"])
		db, _ := asMap(then["db"])
		for _, key := range []string{"added", "changed", "removed"} {
			if len(asMapValue(db[key])) > 0 {
				c.rulef("protocol-scenario-structure", "%s: concurrency step %s must not declare then.db.%s; assert final state in a following sequential step", where, id, key)
			}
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
		fileID, _ := doc["id"].(string)
		if want := schema.Targets.FileID(filepath.Base(file)); fileID != want {
			c.rulef("page-scenario-structure", "%s: id %q must be %q", rel, fileID, want)
		}
		names := map[string]bool{}
		for i, raw := range asList(doc["scenarios"]) {
			sc, _ := asMap(raw)
			name, _ := sc["id"].(string)
			where := fmt.Sprintf("%s.scenarios[%d]", rel, i)
			if name != "" && names[name] {
				c.rulef("page-scenario-structure", "%s: duplicate scenario name %s", where, name)
			}
			names[name] = true
			c.checkPageScenarioItem(where, sc)
		}
	}
}

func (c *Checker) checkPageScenarioItem(where string, sc map[string]any) {
	flowID, _ := sc["flow"].(string)
	if flowID == "" {
		c.rulef("page-scenario-refs", "%s: flow is required", where)
	} else if !c.flowIDs[flowID] {
		c.rulef("page-scenario-refs", "%s: unknown flow %s", where, flowID)
	}
	actor, _ := asMap(sc["actor"])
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
		for service := range c.pageActionServiceClosure(page, info) {
			targets, _ := c.scenarioTables(c.serviceQueryClosure[service])
			for table := range targets {
				allTargets[table] = true
			}
		}
		if dialog, _ := asMap(step["dialog"]); dialog != nil {
			dialogPageID := stringValue(dialog["page"])
			dialogActionName := stringValue(dialog["action"])
			if dialogPage := c.pages[dialogPageID]; dialogPage != nil {
				if dialogAction, ok := dialogPage.Actions[dialogActionName]; ok {
					for service := range c.pageActionServiceClosure(dialogPage, dialogAction) {
						targets, _ := c.scenarioTables(c.serviceQueryClosure[service])
						for table := range targets {
							allTargets[table] = true
						}
					}
				}
			}
		}
	}
	given, _ := asMap(sc["given"])
	givenDB := asMapValue(given["db"])
	covered := map[string]bool{}
	for rawTable, rawRows := range givenDB {
		table := c.resolveTableID(rawTable)
		covered[table] = true
		if !allTargets[table] {
			c.rulef("page-scenario-db", "%s: given.db table %s is not in the action service chain of %s", where, table, flowID)
		}
		for _, msg := range c.scenarioRowErrors(where, "given.db."+rawTable, table, rawRows, false) {
			c.rulef("page-scenario-db", "%s", msg)
		}
	}
	stepIDs := map[string]bool{}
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
		operationID := stringValue(step["operation"])
		pageID := stringValue(step["page"])
		actionName := stringValue(step["action"])
		page := c.pages[pageID]
		if flowID != "" && !c.flowOperations[flowID][operationID] {
			c.rulef("page-scenario-refs", "%s: operation %s is not declared in flow %s", whereStep, operationID, flowID)
		}
		if page == nil {
			c.rulef("page-scenario-refs", "%s: unknown page %s", whereStep, pageID)
			continue
		}
		action, ok := page.Actions[actionName]
		if !ok {
			c.rulef("page-scenario-refs", "%s: action %s is not declared on page %s", whereStep, actionName, pageID)
			continue
		}
		dialog, _ := asMap(step["dialog"])
		effectiveAction := action
		effectivePage := page
		var dialogPage *pageInfo
		dialogActionName := ""
		if dialog != nil {
			dialogPageID := stringValue(dialog["page"])
			dialogActionName = stringValue(dialog["action"])
			dialogPage = c.pages[dialogPageID]
			if dialogPage == nil {
				c.rulef("page-scenario-refs", "%s: unknown dialog page %s", whereStep, dialogPageID)
			} else {
				if dialogPage.IsRoute {
					c.rulef("page-scenario-refs", "%s: dialog page %s is route-mounted", whereStep, dialogPageID)
				}
				var okDialog bool
				effectiveAction, okDialog = dialogPage.Actions[dialogActionName]
				if !okDialog {
					c.rulef("page-scenario-refs", "%s: dialog action %s is not declared on %s", whereStep, dialogActionName, dialogPageID)
				} else {
					effectivePage = dialogPage
				}
			}
			opened := false
			for _, stepInfo := range action.Steps {
				if stepInfo.Kind == "views" && stepInfo.Views.Kind == "open_page" && stepInfo.Views.Target == dialogPageID {
					opened = true
				}
			}
			if !opened {
				c.rulef("page-scenario-refs", "%s: host action %s.%s does not open %s", whereStep, pageID, actionName, dialogPageID)
			}
		}
		owner := flowID + ".operations." + operationID
		if !c.actionHasOperation(effectivePage, effectiveAction, owner) {
			c.rulef("page-scenario-refs", "%s: page action %s.%s does not invoke %s", whereStep, effectivePage.ID, actionName, owner)
		}
		if dialog != nil && dialogPage != nil {
			if input, _ := asMap(dialog["input"]); input != nil {
				for key := range input {
					if _, ok := dialogPage.Fields[key]; !ok {
						c.rulef("page-scenario-refs", "%s: dialog.input %s is not a field of page %s", whereStep, key, dialogPage.ID)
					}
				}
			}
			if len(effectiveAction.Steps) > 0 {
				hasClose := false
				for _, stepInfo := range effectiveAction.Steps {
					if stepInfo.Kind == "views" && stepInfo.Views.Kind == "close_self" {
						hasClose = true
					}
				}
				if !hasClose {
					c.rulef("page-scenario-refs", "%s: dialog action %s.%s must close the dialog", whereStep, dialogPage.ID, dialogActionName)
				}
			}
		}
		for _, ruleID := range stringList(step["rules"]) {
			if ruleID != "" && flowID != "" && !c.flowOperationRules[flowID][operationID][ruleID] {
				c.rulef("page-scenario-refs", "%s: rule %s is not declared in operation %s", whereStep, ruleID, operationID)
			}
		}
		// 协议层引用必须覆盖动作的全部 operation protocol。
		actionOps := c.pageActionProtocols(page, action)
		for opID := range c.pageActionProtocols(effectivePage, effectiveAction) {
			actionOps[opID] = true
		}
		coveredOps := map[string]bool{}
		for _, ref := range stringList(step["protocols"]) {
			ops, ok := c.protocolCases[ref]
			if !ok {
				c.rulef("page-scenario-protocols", "%s: unknown protocol scenario %s", whereStep, ref)
				continue
			}
			hit := false
			for opID := range ops {
				if actionOps[opID] {
					coveredOps[opID] = true
					hit = true
				}
			}
			if !hit {
				c.rulef("page-scenario-protocols", "%s: protocol scenario %s does not cover any operation of action %s", whereStep, ref, actionName)
			}
		}
		for opID := range actionOps {
			if !coveredOps[opID] {
				c.rulef("page-scenario-protocols", "%s: operation %s is not covered by any referenced protocol scenario", whereStep, opID)
			}
		}
		for key := range asMapValue(step["input"]) {
			if _, ok := page.Fields[key]; !ok {
				c.rulef("page-scenario-refs", "%s: input %s is not a field of page %s", whereStep, key, pageID)
			}
		}
		stepWrites := map[string]bool{}
		for service := range c.pageActionServiceClosure(page, action) {
			_, writes := c.scenarioTables(c.serviceQueryClosure[service])
			for table := range writes {
				stepWrites[table] = true
			}
		}
		for service := range c.pageActionServiceClosure(effectivePage, effectiveAction) {
			_, writes := c.scenarioTables(c.serviceQueryClosure[service])
			for table := range writes {
				stepWrites[table] = true
			}
		}
		pageRoute := c.pageRouteByPage[pageID]
		routeParams := pathParams(pageRoute, c.routePaths)
		pathParamsDecl := asMapValue(step["path_params"])
		for key := range routeParams {
			if _, ok := pathParamsDecl[key]; !ok {
				c.rulef("page-scenario-refs", "%s: path_params missing route parameter %s", whereStep, key)
			}
		}
		for key := range pathParamsDecl {
			if !routeParams[key] {
				c.rulef("page-scenario-refs", "%s: path_params.%s is not a route parameter of %s", whereStep, key, pageRoute)
			}
		}
		row, hasRow := asMap(step["row"])
		if hasRow {
			tableID := stringValue(row["table"])
			w, ok := page.Widgets[tableID]
			if !ok || w.Widget != "table" {
				c.rulef("page-scenario-refs", "%s: row.table %s is not a table widget of %s", whereStep, tableID, pageID)
			} else if _, ok := page.Sources[w.Source]; ok {
				allowed := c.pageSourceFieldSensitivity(w.Source, page)
				for key := range asMapValue(row["key"]) {
					if len(allowed) > 0 {
						if _, ok := allowed[key]; !ok {
							c.rulef("page-scenario-refs", "%s: row.key %s is not returned by source %s", whereStep, key, w.Source)
						}
					}
				}
			}
		}
		then, _ := asMap(step["then"])
		if route := stringValue(then["route"]); route != "" && !c.routeExists(route) {
			c.rulef("page-scenario-refs", "%s: unknown route %s", whereStep, route)
		}
		for _, rawVisible := range asList(then["visible"]) {
			id, _ := rawVisible.(string)
			if id != "" {
				if _, ok := page.Widgets[id]; !ok {
					c.rulef("page-scenario-refs", "%s: visible widget %s is not in page %s", whereStep, id, pageID)
				}
			}
		}
		for _, rawHidden := range asList(then["hidden"]) {
			id, _ := rawHidden.(string)
			if id != "" {
				if _, ok := page.Widgets[id]; !ok {
					c.rulef("page-scenario-refs", "%s: hidden widget %s is not in page %s", whereStep, id, pageID)
				}
			}
		}
		code := stringValue(then["error"])
		dimension := stringValue(step["dimension"])
		if dimension == "positive" && code != "" {
			c.rulef("page-scenario-dimension", "%s: positive step must not declare then.error", whereStep)
		}
		if dimension == "negative" {
			if code == "" {
				c.rulef("page-scenario-dimension", "%s: negative step requires then.error", whereStep)
			} else if !c.pageActionErrorCodes(page, action)[code] && !c.pageActionErrorCodes(effectivePage, effectiveAction)[code] {
				c.rulef("page-scenario-dimension", "%s: then.error %s is not declared by action %s or its operations", whereStep, code, actionName)
			}
		}
		for key := range asMapValue(then["sources"]) {
			if _, ok := page.Sources[key]; !ok {
				c.rulef("page-scenario-refs", "%s: then.sources.%s is not a source key of %s", whereStep, key, pageID)
			}
		}
		for _, rawEvent := range asList(then["events"]) {
			event, _ := rawEvent.(string)
			if event != "" {
				if _, ok := c.queuePayloads[event]; !ok {
					c.rulef("page-scenario-refs", "%s: unknown message %s", whereStep, event)
				}
			}
		}
		db, _ := asMap(then["db"])
		if stringValue(db["unchanged"]) != "strict" {
			c.rulef("page-scenario-structure", "%s: then.db.unchanged must be strict", whereStep)
		}
		for _, msg := range c.scenarioIgnoreErrors(whereStep, db, stepWrites) {
			c.rulef("page-scenario-db", "%s", msg)
		}
		for _, key := range []string{"added", "changed", "removed"} {
			rowsByTable := asMapValue(db[key])
			for rawTable, rawRows := range rowsByTable {
				table := c.resolveTableID(rawTable)
				covered[table] = true
				if !stepWrites[table] {
					c.rulef("page-scenario-db", "%s: then.db.%s table %s is not written by action %s.%s", whereStep, key, table, pageID, actionName)
				}
				for _, msg := range c.scenarioRowErrors(whereStep, "then.db."+key+"."+rawTable, table, rawRows, key == "changed") {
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
			if name, _ := prop["id"].(string); name == segment {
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
	for rawTable, rawColumns := range ignore {
		table := c.resolveTableID(rawTable)
		columns := stringList(rawColumns)
		if len(columns) == 0 {
			errs = append(errs, fmt.Sprintf("%s: ignore_columns.%s must not be empty", where, table))
			continue
		}
		if !writes[table] {
			errs = append(errs, fmt.Sprintf("%s: ignore_columns table %s is not written by this step", where, table))
		}
		_, inAdded := added[rawTable]
		_, inChanged := changed[rawTable]
		if !inAdded && !inChanged {
			errs = append(errs, fmt.Sprintf("%s: ignore_columns.%s is only allowed with added or changed rows", where, table))
		}
		if len(asList(added[rawTable])) == 0 && len(asList(changed[rawTable])) == 0 {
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
		for index, rawRow := range asList(added[rawTable]) {
			row, _ := asMap(rawRow)
			for column := range ignored {
				if _, ok := row[column]; ok {
					errs = append(errs, fmt.Sprintf("%s: then.db.added.%s[%d] must omit ignored column %s", where, table, index, column))
				}
			}
		}
		for index, rawRow := range asList(changed[rawTable]) {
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
