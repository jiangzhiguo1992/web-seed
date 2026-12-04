// gen_scenarios 把 contracts/scenarios/{http,pages} 投影为验收清单。
//
// 用法（在 scripts/cmd 下）：
//
//	go run ./gen_scenarios -root ../..
//	go run ./gen_scenarios -root ../..
//	go run ./gen_scenarios -root ../.. -check
package main

import (
	"bytes"
	"flag"
	"fmt"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
	"gopkg.in/yaml.v3"
)

type httpInfo struct {
	Method     string
	Path       string
	Service    string
	Statuses   []int
	Codes      []string
	CodeStatus map[string]int
	CodeBiz    map[string]int
	Secured    bool
	HasBody    bool
	Deprecated bool
}

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "only verify manifests are up to date")
	strict := flag.Bool("strict", false, "fail on any coverage gap across protocols, tables and pages")
	strictProtocols := flag.Bool("strict-protocols", false, "fail on protocol coverage gaps")
	strictTables := flag.Bool("strict-tables", false, "fail on table coverage gaps")
	strictPages := flag.Bool("strict-pages", false, "fail on page coverage gaps")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	protocolDoc, protocolCoverage, err := buildProtocols(abs)
	if err != nil {
		fail(err)
	}
	tableDoc, tableCoverage, err := buildTables(abs)
	if err != nil {
		fail(err)
	}
	pageDoc, pageCoverage, err := buildPages(abs)
	if err != nil {
		fail(err)
	}
	protocolGaps := coverageGaps(protocolCoverage)
	tableGaps := tableCoverageGaps(tableCoverage)
	pageGaps := pageCoverageGaps(pageCoverage)
	gaps := collectGaps(*strict, *strictProtocols, *strictTables, *strictPages, protocolGaps, tableGaps, pageGaps)
	if len(gaps) > 0 {
		fail(fmt.Errorf("scenario coverage gaps:\n%s", strings.Join(gaps, "\n")))
	}
	targets := []struct {
		path string
		body []byte
	}{
		{filepath.Join(abs, "contracts/generated/scenarios/protocols/http/manifest.yaml"), protocolDoc},
		{filepath.Join(abs, "contracts/generated/scenarios/tables.yaml"), tableDoc},
		{filepath.Join(abs, "contracts/generated/scenarios/pages.yaml"), pageDoc},
	}
	if *check {
		for _, target := range targets {
			got, err := os.ReadFile(target.path)
			if err != nil {
				fail(fmt.Errorf("%s: %w (run make gen-scenarios)", target.path, err))
			}
			if !bytes.Equal(got, target.body) {
				fail(fmt.Errorf("%s is not up to date; run make gen-scenarios", target.path))
			}
		}
		fmt.Println("scenarios: OK")
		return
	}
	for _, target := range targets {
		if err := os.MkdirAll(filepath.Dir(target.path), 0o755); err != nil {
			fail(err)
		}
		if err := os.WriteFile(target.path, target.body, 0o644); err != nil {
			fail(err)
		}
		fmt.Println("generated", target.path)
	}
	// 旧版单文件清单已拆分；删除以免误导。
	for _, legacy := range []string{
		filepath.Join(abs, "contracts/generated/scenarios/manifest.yaml"),
		filepath.Join(abs, "contracts/generated/scenarios/http.yaml"),
	} {
		if _, err := os.Stat(legacy); err == nil {
			if err := os.Remove(legacy); err != nil {
				fail(err)
			}
			fmt.Println("removed", legacy)
		}
	}
}

type httpStepEntry struct {
	ID        string         `yaml:"id"`
	Dimension string         `yaml:"dimension"`
	Operation string         `yaml:"operation"`
	Rules     []string       `yaml:"rules,omitempty"`
	Faults    []string       `yaml:"faults,omitempty"`
	Tables    []string       `yaml:"tables,omitempty"`
	HTTP      httpManifest   `yaml:"http"`
	Scenario  map[string]any `yaml:"scenario"`
}

type protocolScenarioEntry struct {
	ID      string          `yaml:"id"`
	Pending bool            `yaml:"pending,omitempty"`
	Actor   map[string]any  `yaml:"actor"`
	Given   map[string]any  `yaml:"given"`
	Steps   []httpStepEntry `yaml:"steps"`
}

type pageStepEntry struct {
	ID        string         `yaml:"id"`
	Dimension string         `yaml:"dimension"`
	Operation string         `yaml:"operation"`
	Page      string         `yaml:"page"`
	Action    string         `yaml:"action"`
	Rules     []string       `yaml:"rules,omitempty"`
	Protocols []string       `yaml:"protocols,omitempty"`
	Services  []string       `yaml:"services,omitempty"`
	Scenario  map[string]any `yaml:"scenario"`
}

type pageScenarioEntry struct {
	ID      string          `yaml:"id"`
	Pending bool            `yaml:"pending,omitempty"`
	Flow    string          `yaml:"flow"`
	Actor   map[string]any  `yaml:"actor"`
	Given   map[string]any  `yaml:"given"`
	Pages   []string        `yaml:"pages"`
	Steps   []pageStepEntry `yaml:"steps"`
}

type pageCoverageEntry struct {
	Flow      string `yaml:"flow"`
	Page      string `yaml:"page"`
	Action    string `yaml:"action"`
	Scenarios int    `yaml:"scenarios"`
}

func buildProtocols(root string) ([]byte, []coverageEntry, error) {
	policy, err := loadPolicy(root)
	if err != nil {
		return nil, nil, err
	}
	ops, err := loadHTTPOps(root, policy)
	if err != nil {
		return nil, nil, err
	}
	biz, err := loadErrorBizCodes(root)
	if err != nil {
		return nil, nil, err
	}
	for code, status := range biz.status {
		for id, info := range ops {
			if !containsString(info.Codes, code) {
				continue
			}
			info.CodeStatus[code] = status
			info.CodeBiz[code] = biz.code[code]
			ops[id] = info
		}
	}
	files, err := filepath.Glob(filepath.Join(root, "contracts/scenarios/protocols/http/*.yaml"))
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(files)
	out := []protocolScenarioEntry{}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["scenarios"]) {
			scenario := asMap(raw)
			name, _ := scenario["id"].(string)
			pending, _ := scenario["pending"].(bool)
			entry := protocolScenarioEntry{ID: fileID + ".scenarios." + name, Pending: pending, Actor: asMap(scenario["actor"]), Given: asMap(scenario["given"])}
			for _, rawStep := range asList(scenario["steps"]) {
				step := asMap(rawStep)
				opID, _ := step["operation"].(string)
				info, ok := ops[opID]
				if !ok {
					return nil, nil, fmt.Errorf("%s: unknown operation %s", file, opID)
				}
				entry.Steps = append(entry.Steps, httpStepEntry{
					ID:        stringValue(step["id"]),
					Dimension: stringValue(step["dimension"]),
					Operation: opID,
					Rules:     stringValues(step["rules"]),
					Faults:    stringValues(step["faults"]),
					Tables:    stringValues(step["tables"]),
					HTTP: httpManifest{
						Method:   info.Method,
						Path:     info.Path,
						Service:  info.Service,
						Statuses: effectiveStatuses(info, policy),
						Codes:    info.Codes,
					},
					Scenario: step,
				})
			}
			out = append(out, entry)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	coverage := buildCoverage(ops, out)
	manifest := map[string]any{
		"schema_version": 1,
		"generated_from": "contracts/scenarios/protocols/http",
		"scenarios":      out,
		"coverage":       coverage,
	}
	b, err := marshal(manifest)
	return b, coverage, err
}

func buildPages(root string) ([]byte, []pageCoverageEntry, error) {
	calls := loadPageActionCalls(root)
	files, err := filepath.Glob(filepath.Join(root, "contracts/scenarios/pages/*.yaml"))
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(files)
	out := []pageScenarioEntry{}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["scenarios"]) {
			scenario := asMap(raw)
			name, _ := scenario["id"].(string)
			flow, _ := scenario["flow"].(string)
			pending, _ := scenario["pending"].(bool)
			entry := pageScenarioEntry{ID: fileID + ".scenarios." + name, Pending: pending, Flow: flow, Actor: asMap(scenario["actor"]), Given: asMap(scenario["given"])}
			pages := map[string]bool{}
			for _, rawStep := range asList(scenario["steps"]) {
				step := asMap(rawStep)
				page, _ := step["page"].(string)
				pages[page] = true
				action := stringValue(step["action"])
				entry.Steps = append(entry.Steps, pageStepEntry{
					ID:        stringValue(step["id"]),
					Dimension: stringValue(step["dimension"]),
					Operation: stringValue(step["operation"]),
					Page:      page,
					Action:    action,
					Rules:     stringValues(step["rules"]),
					Protocols: stringValues(step["protocols"]),
					Services:  calls[page+"."+action],
					Scenario:  step,
				})
			}
			for page := range pages {
				entry.Pages = append(entry.Pages, page)
			}
			sort.Strings(entry.Pages)
			out = append(out, entry)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	coverage := buildPageCoverage(root, out)
	manifest := map[string]any{
		"schema_version": 1,
		"generated_from": "contracts/scenarios/pages",
		"scenarios":      out,
		"coverage":       coverage,
	}
	b, err := marshal(manifest)
	return b, coverage, err
}

func collectGaps(all, protocols, tables, pages bool, protocolGaps, tableGaps, pageGaps []string) []string {
	var gaps []string
	if all || protocols {
		gaps = append(gaps, protocolGaps...)
	}
	if all || tables {
		gaps = append(gaps, tableGaps...)
	}
	if all || pages {
		gaps = append(gaps, pageGaps...)
	}
	return gaps
}

func coverageGaps(coverage []coverageEntry) []string {
	var gaps []string
	for _, entry := range coverage {
		if entry.Scenarios == 0 {
			gaps = append(gaps, fmt.Sprintf("%s: no scenario", entry.Operation))
			continue
		}
		for _, status := range entry.MissingStatuses {
			gaps = append(gaps, fmt.Sprintf("%s: no 2xx scenario for %d", entry.Operation, status))
		}
		for _, code := range entry.Codes {
			if !code.Covered {
				gaps = append(gaps, fmt.Sprintf("%s: no scenario for %s (%d)", entry.Operation, code.Code, code.Status))
			}
		}
	}
	return gaps
}

type codeCoverage struct {
	Code    string `yaml:"code"`
	Status  int    `yaml:"status"`
	Covered bool   `yaml:"covered"`
}

type coverageEntry struct {
	Operation       string         `yaml:"operation"`
	Method          string         `yaml:"method"`
	Path            string         `yaml:"path"`
	Service         string         `yaml:"service"`
	Scenarios       int            `yaml:"scenarios"`
	SuccessStatuses []int          `yaml:"success_statuses"`
	CoveredStatuses []int          `yaml:"covered_statuses"`
	MissingStatuses []int          `yaml:"missing_statuses"`
	Codes           []codeCoverage `yaml:"codes"`
}

func buildCoverage(ops map[string]httpInfo, scenarios []protocolScenarioEntry) []coverageEntry {
	type opCoverage struct {
		ids      map[string]bool
		statuses map[int]bool
		bizCodes map[int]bool
	}
	byOp := map[string]*opCoverage{}
	for _, sc := range scenarios {
		for _, step := range sc.Steps {
			cov := byOp[step.Operation]
			if cov == nil {
				cov = &opCoverage{ids: map[string]bool{}, statuses: map[int]bool{}, bizCodes: map[int]bool{}}
				byOp[step.Operation] = cov
			}
			cov.ids[sc.ID] = true
			then := asMap(step.Scenario["then"])
			response := asMap(then["response"])
			if status, ok := intValue(response["status"]); ok {
				cov.statuses[status] = true
			}
			if body := asMap(response["body"]); body != nil {
				if code, ok := intValue(body["code"]); ok {
					cov.bizCodes[code] = true
				}
			}
		}
	}
	ids := make([]string, 0, len(ops))
	for id := range ops {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]coverageEntry, 0, len(ids))
	for _, id := range ids {
		info := ops[id]
		cov := byOp[id]
		entry := coverageEntry{Operation: id, Method: info.Method, Path: info.Path, Service: info.Service}
		if cov != nil {
			entry.Scenarios = len(cov.ids)
		}
		for _, status := range info.Statuses {
			if status >= 200 && status < 300 {
				entry.SuccessStatuses = append(entry.SuccessStatuses, status)
				if cov != nil && cov.statuses[status] {
					entry.CoveredStatuses = append(entry.CoveredStatuses, status)
				} else {
					entry.MissingStatuses = append(entry.MissingStatuses, status)
				}
			}
		}
		for _, code := range info.Codes {
			item := codeCoverage{Code: code, Status: info.CodeStatus[code]}
			if cov != nil && cov.statuses[item.Status] && cov.bizCodes[info.CodeBiz[code]] {
				item.Covered = true
			}
			entry.Codes = append(entry.Codes, item)
		}
		out = append(out, entry)
	}
	return out
}

// buildPageCoverage 列出所有带 flow 认领的页面动作及其场景覆盖数。
func buildPageCoverage(root string, scenarios []pageScenarioEntry) []pageCoverageEntry {
	counts := map[string]int{}
	for _, sc := range scenarios {
		seen := map[string]bool{}
		for _, step := range sc.Steps {
			key := step.Page + "|" + step.Action
			if seen[key] {
				continue
			}
			seen[key] = true
			counts[key]++
		}
	}
	files, _ := filepath.Glob(filepath.Join(root, "contracts/features/pages/*.yaml"))
	out := []pageCoverageEntry{}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		page, _ := doc["id"].(string)
		for action, raw := range asMap(doc["actions"]) {
			item := asMap(raw)
			flow := ""
			for _, rawStep := range asList(item["steps"]) {
				step := asMap(rawStep)
				if stringValue(step["kind"]) != "operations" {
					continue
				}
				operation := stringValue(step["operation"])
				if idx := strings.Index(operation, ".operations."); idx >= 0 {
					flow = operation[:idx]
					break
				}
			}
			if flow == "" {
				continue
			}
			out = append(out, pageCoverageEntry{
				Flow:      flow,
				Page:      page,
				Action:    action,
				Scenarios: counts[page+"|"+action],
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Flow != out[j].Flow {
			return out[i].Flow < out[j].Flow
		}
		if out[i].Page != out[j].Page {
			return out[i].Page < out[j].Page
		}
		return out[i].Action < out[j].Action
	})
	return out
}

func pageCoverageGaps(coverage []pageCoverageEntry) []string {
	var gaps []string
	for _, entry := range coverage {
		if entry.Scenarios == 0 {
			gaps = append(gaps, fmt.Sprintf("%s.%s: no page scenario", entry.Page, entry.Action))
		}
	}
	return gaps
}

type tableCaseEntry struct {
	ID        string         `yaml:"id"`
	Query     string         `yaml:"query"`
	Dimension string         `yaml:"dimension"`
	Given     map[string]any `yaml:"given"`
	Input     map[string]any `yaml:"input"`
	Expect    map[string]any `yaml:"expect"`
}

type tableScenarioEntry struct {
	ID    string           `yaml:"id"`
	Cases []tableCaseEntry `yaml:"cases"`
}

type tableCoverageEntry struct {
	Query         string   `yaml:"query"`
	Cases         int      `yaml:"cases"`
	Positive      int      `yaml:"positive"`
	Negative      int      `yaml:"negative"`
	Errors        []string `yaml:"errors"`
	CoveredErrors []string `yaml:"covered_errors"`
	MissingErrors []string `yaml:"missing_errors"`
}

func buildTables(root string) ([]byte, []tableCoverageEntry, error) {
	files, err := filepath.Glob(filepath.Join(root, "contracts/scenarios/tables/*.yaml"))
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(files)
	out := []tableScenarioEntry{}
	byQuery := map[string][]tableCaseEntry{}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, nil, err
		}
		fileID, _ := doc["id"].(string)
		entry := tableScenarioEntry{ID: fileID}
		for _, raw := range asList(doc["scenarios"]) {
			sc := asMap(raw)
			name, _ := sc["id"].(string)
			c := tableCaseEntry{
				ID:        fileID + ".scenarios." + name,
				Query:     stringValue(sc["query"]),
				Dimension: stringValue(sc["dimension"]),
				Given:     asMap(sc["given"]),
				Input:     asMap(sc["input"]),
				Expect:    asMap(sc["expect"]),
			}
			entry.Cases = append(entry.Cases, c)
			byQuery[c.Query] = append(byQuery[c.Query], c)
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	coverage := buildTableCoverage(root, byQuery)
	manifest := map[string]any{
		"schema_version": 1,
		"generated_from": "contracts/scenarios/tables",
		"scenarios":      out,
		"coverage":       coverage,
	}
	b, err := marshal(manifest)
	return b, coverage, err
}

func buildTableCoverage(root string, byQuery map[string][]tableCaseEntry) []tableCoverageEntry {
	type queryMeta struct {
		id     string
		errors []string
	}
	queries := map[string]queryMeta{}
	files, _ := filepath.Glob(filepath.Join(root, "contracts/data/queries/*.yaml"))
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["queries"]) {
			item := asMap(raw)
			name, _ := item["id"].(string)
			if fileID == "" || name == "" {
				continue
			}
			qid := fileID + ".queries." + name
			queries[qid] = queryMeta{id: qid, errors: stringValues(item["errors"])}
		}
	}
	ids := make([]string, 0, len(queries))
	for id := range queries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []tableCoverageEntry{}
	for _, id := range ids {
		meta := queries[id]
		entry := tableCoverageEntry{Query: id, Errors: meta.errors}
		covered := map[string]bool{}
		for _, c := range byQuery[id] {
			entry.Cases++
			switch c.Dimension {
			case "positive":
				entry.Positive++
			case "negative":
				entry.Negative++
			}
			if code := stringValue(asMap(c.Expect)["error"]); code != "" {
				covered[code] = true
			}
		}
		for _, code := range meta.errors {
			if covered[code] {
				entry.CoveredErrors = append(entry.CoveredErrors, code)
			} else {
				entry.MissingErrors = append(entry.MissingErrors, code)
			}
		}
		out = append(out, entry)
	}
	return out
}

func tableCoverageGaps(coverage []tableCoverageEntry) []string {
	var gaps []string
	for _, entry := range coverage {
		if entry.Cases == 0 {
			gaps = append(gaps, fmt.Sprintf("%s: no table scenario", entry.Query))
			continue
		}
		if entry.Positive == 0 {
			gaps = append(gaps, fmt.Sprintf("%s: no positive table scenario", entry.Query))
		}
		for _, code := range entry.MissingErrors {
			gaps = append(gaps, fmt.Sprintf("%s: no scenario for %s", entry.Query, code))
		}
	}
	return gaps
}

func snakeCase(name string) string {
	s := regexp.MustCompile(`([A-Z]+)([A-Z][a-z])`).ReplaceAllString(name, `${1}_${2}`)
	s = regexp.MustCompile(`([a-z0-9])([A-Z])`).ReplaceAllString(s, `${1}_${2}`)
	return strings.ToLower(s)
}

func intValue(v any) (int, bool) {
	switch value := v.(type) {
	case int:
		return value, true
	case int64:
		return int(value), true
	}
	return 0, false
}

type errorBizCodes struct {
	code   map[string]int
	status map[string]int
}

func loadErrorBizCodes(root string) (errorBizCodes, error) {
	out := errorBizCodes{code: map[string]int{}, status: map[string]int{}}
	files, err := filepath.Glob(filepath.Join(root, "contracts/platform/errors/*.yaml"))
	if err != nil {
		return out, err
	}
	for _, file := range files {
		if filepath.Base(file) == "_base.yaml" {
			continue
		}
		doc, err := loadYAML(file)
		if err != nil {
			return out, err
		}
		for _, raw := range asList(doc["errors"]) {
			item := asMap(raw)
			code, _ := item["code"].(string)
			if code == "" {
				continue
			}
			if biz, ok := intValue(item["biz_code"]); ok {
				out.code[code] = biz
			}
			if status, ok := intValue(item["status"]); ok {
				out.status[code] = status
			}
		}
	}
	return out, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func stringValues(v any) []string {
	out := []string{}
	for _, raw := range asList(v) {
		if s, ok := raw.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// loadPageActionCalls 返回 page.action → 通过 flow operation 调用的 service 列表。
func loadPageActionCalls(root string) map[string][]string {
	operationServices := loadFlowOperationServices(root)
	out := map[string][]string{}
	files, _ := filepath.Glob(filepath.Join(root, "contracts/features/pages/*.yaml"))
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		page, _ := doc["id"].(string)
		sourcesDoc := asMap(doc["sources"])
		sources := asMap(sourcesDoc["data"])
		for action, raw := range asMap(doc["actions"]) {
			item := asMap(raw)
			for _, rawStep := range asList(item["steps"]) {
				step := asMap(rawStep)
				if stringValue(step["kind"]) != "operations" {
					continue
				}
				operation := stringValue(step["operation"])
				if operation == "" {
					if source := asMap(sources[stringValue(step["source"])]); source != nil {
						operation = stringValue(source["operation"])
					}
				}
				if page != "" && action != "" && operation != "" {
					out[page+"."+action] = append(out[page+"."+action], operationServices[operation]...)
				}
			}
		}
	}
	return out
}

// loadFlowOperationServices 返回 flow operation → HTTP protocol 对应的 service 列表。
func loadFlowOperationServices(root string) map[string][]string {
	protocolServices := map[string]string{}
	httpFiles, _ := filepath.Glob(filepath.Join(root, "contracts/capabilities/protocols/http/*.yaml"))
	for _, file := range httpFiles {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		contractid.NormalizeHTTPDoc(doc)
		paths := asMap(doc["paths"])
		for _, rawPath := range paths {
			path := asMap(rawPath)
			for _, rawOp := range path {
				op := asMap(rawOp)
				if id, service := stringValue(op["x-contract-id"]), stringValue(op["x-service"]); id != "" && service != "" {
					protocolServices[id] = service
				}
			}
		}
	}
	out := map[string][]string{}
	flowFiles, _ := filepath.Glob(filepath.Join(root, "contracts/features/flows/*.yaml"))
	for _, file := range flowFiles {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		flow, _ := doc["id"].(string)
		for _, raw := range asList(doc["operations"]) {
			operation := asMap(raw)
			id := stringValue(operation["id"])
			if flow == "" || id == "" {
				continue
			}
			seen := map[string]bool{}
			for _, rawStep := range asList(operation["steps"]) {
				step := asMap(rawStep)
				service := protocolServices[stringValue(step["protocols"])]
				if service != "" && !seen[service] {
					seen[service] = true
					out[flow+".operations."+id] = append(out[flow+".operations."+id], service)
				}
			}
		}
	}
	return out
}

type scenarioPolicy = openapispec.HTTPPolicy

func loadPolicy(root string) (scenarioPolicy, error) {
	return openapispec.LoadHTTPPolicy(root)
}

type httpManifest struct {
	Method   string   `yaml:"method"`
	Path     string   `yaml:"path"`
	Service  string   `yaml:"service"`
	Statuses []int    `yaml:"statuses"`
	Codes    []string `yaml:"codes"`
}

func effectiveStatuses(info httpInfo, policy scenarioPolicy) []int {
	return policy.EffectiveStatuses(info.Statuses, info.Secured, info.HasBody, info.Deprecated)
}

func loadHTTPOps(root string, policy scenarioPolicy) (map[string]httpInfo, error) {
	files, err := filepath.Glob(filepath.Join(root, "contracts/capabilities/protocols/http/*.yaml"))
	if err != nil {
		return nil, err
	}
	resolve := func(string) (map[string]any, error) { return map[string]any{"type": "string"}, nil }
	out := map[string]httpInfo{}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		contractid.NormalizeHTTPDoc(doc)
		if err := openapispec.NormalizeHTTPDocument(doc, resolve, false, openapispec.HTTPNormalizeOptions{TransportHeaders: policy.TransportHeaders, BodyTypes: policy.BodyTypes}); err != nil {
			return nil, err
		}
		for path, rawItem := range asMap(doc["paths"]) {
			for method, rawOp := range asMap(rawItem) {
				op := asMap(rawOp)
				if op == nil {
					continue
				}
				id, _ := op["x-contract-id"].(string)
				service, _ := op["x-service"].(string)
				if id == "" || service == "" {
					continue
				}
				info := httpInfo{Method: method, Path: path, Service: service, CodeStatus: map[string]int{}, CodeBiz: map[string]int{}}
				info.Secured = len(asList(op["security"])) > 0
				info.HasBody = op["requestBody"] != nil
				stability, _ := doc["stability"].(string)
				info.Deprecated = stability == "deprecated"
				for status, rawResp := range asMap(op["responses"]) {
					var n int
					if _, err := fmt.Sscanf(status, "%d", &n); err == nil {
						info.Statuses = append(info.Statuses, n)
					}
					resp := asMap(rawResp)
					for _, raw := range asList(resp["x-error-codes"]) {
						code, _ := raw.(string)
						short := strings.TrimPrefix(code, "platform.errors.")
						if short != "" {
							info.Codes = append(info.Codes, short)
							info.CodeStatus[short] = n
						}
					}
				}
				sort.Ints(info.Statuses)
				sort.Strings(info.Codes)
				out[id] = info
			}
		}
	}
	return out, nil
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

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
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
	return buf.Bytes(), nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-scenarios:", err)
	os.Exit(1)
}
