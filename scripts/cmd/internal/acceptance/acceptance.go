// Package acceptance 是 scenario.protocols.http 的验收执行器。
//
// 依赖注入：HTTP 客户端与数据库快照/种子由调用方提供，便于单测；
// CLI 用 pgx 接真实 PG。执行器只做：构造请求、记录响应、比较持久数据差异。
package acceptance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v4"
)

type Manifest struct {
	Scenarios []Scenario `yaml:"scenarios"`
}

type Scenario struct {
	ID          string   `yaml:"id"`
	Flow        string   `yaml:"flow"`
	Pending     bool     `yaml:"pending"`
	Actor       Actor    `yaml:"actor"`
	Given       Given    `yaml:"given"`
	Steps       []Step   `yaml:"steps"`
	Concurrency []string `yaml:"concurrency"`
}

type Actor struct {
	Anonymous   bool     `yaml:"anonymous"`
	AccountID   int64    `yaml:"account_id"`
	Permissions []string `yaml:"permissions"`
}

type Given struct {
	Clock   string                      `yaml:"clock"`
	IDSeq   []int64                     `yaml:"id_seq"`
	DB      map[string][]map[string]any `yaml:"db"`
	Request RequestMeta                 `yaml:"request"`
}

type RequestMeta struct {
	IP       string `yaml:"ip"`
	DeviceID string `yaml:"device_id"`
	Location string `yaml:"location"`
	Operator string `yaml:"operator"`
}

type Step struct {
	ID        string
	Operation string
	Rules     []string
	Faults    []string
	Clock     string
	HTTP      HTTPInfo
	When      When
	Then      Then
}

type HTTPInfo struct {
	Method  string `yaml:"method"`
	Path    string `yaml:"path"`
	Service string `yaml:"service"`
}

type When struct {
	Path    map[string]any
	Query   map[string]any
	Headers map[string]any
	Body    any
}

type Then struct {
	Response Response
	DB       DBExpect
	Events   []string
}

type Response struct {
	Status       int
	Headers      map[string]any
	Body         any
	IgnoreFields []string
}

type DBExpect struct {
	Added         map[string][]map[string]any `yaml:"added"`
	Changed       map[string][]map[string]any `yaml:"changed"`
	Removed       map[string][]map[string]any `yaml:"removed"`
	IgnoreColumns map[string][]string         `yaml:"ignore_columns"`
	Unchanged     string                      `yaml:"unchanged"`
}

type ChangedRow struct {
	Table string
	Key   map[string]any
	Set   map[string]any
}

type Diff struct {
	Added   map[string][]map[string]any
	Changed map[string][]ChangedRow
	Removed map[string][]map[string]any
}

type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

type Store interface {
	Reset(ctx context.Context, clock string) error
	Seed(ctx context.Context, rows map[string][]map[string]any) error
	Snapshot(ctx context.Context, tables []string) (map[string][]map[string]any, error)
}

// Runner 串行执行场景：Store 与 Client 不要求并发安全；
// 每次 RunScenario 会 Reset 数据库，不能并行跑多个场景。
type Runner struct {
	BaseURL string
	Client  Doer
	Store   Store
	// Tables 为空时只快照场景涉及的表；CLI 传 AllTables() 做整库 diff。
	Tables []string
}

type Report struct {
	Scenarios []ScenarioReport
}

type ScenarioReport struct {
	ID    string
	Flow  string
	Steps []StepReport
	Err   error
}

type StepReport struct {
	StepID     string
	Operation  string
	Status     int
	WantStatus int
	Errors     []string
	Warnings   []string
	Diff       Diff
}

func (r Report) OK() bool {
	for _, sc := range r.Scenarios {
		if sc.Err != nil {
			return false
		}
		for _, step := range sc.Steps {
			if len(step.Errors) > 0 {
				return false
			}
		}
	}
	return true
}

// RunAll 为每个场景重置数据库、灌入 given、逐步执行并断言。
func (r *Runner) RunAll(ctx context.Context, manifest Manifest) (Report, error) {
	report := Report{}
	for _, scenario := range manifest.Scenarios {
		scReport := r.RunScenario(ctx, scenario)
		report.Scenarios = append(report.Scenarios, scReport)
		if scReport.Err != nil {
			return report, scReport.Err
		}
	}
	return report, nil
}

func (r *Runner) RunScenario(ctx context.Context, scenario Scenario) ScenarioReport {
	report := ScenarioReport{ID: scenario.ID, Flow: scenario.Flow}
	if r.Client == nil || r.Store == nil {
		report.Err = fmt.Errorf("runner requires HTTP client and store")
		return report
	}
	if err := r.Store.Reset(ctx, scenario.Given.Clock); err != nil {
		report.Err = fmt.Errorf("reset: %w", err)
		return report
	}
	if err := r.Store.Seed(ctx, scenario.Given.DB); err != nil {
		report.Err = fmt.Errorf("seed: %w", err)
		return report
	}
	tables := r.Tables
	if len(tables) == 0 {
		tables = scenarioTables(scenario)
	}
	before, err := r.Store.Snapshot(ctx, tables)
	if err != nil {
		report.Err = fmt.Errorf("snapshot: %w", err)
		return report
	}
	inGroup := map[string]bool{}
	for _, id := range scenario.Concurrency {
		inGroup[id] = true
	}
	handledConcurrent := map[string]bool{}
	for _, step := range scenario.Steps {
		if inGroup[step.ID] {
			if handledConcurrent[step.ID] {
				continue
			}
			group := make([]Step, 0, len(scenario.Concurrency))
			for _, candidate := range scenario.Steps {
				if inGroup[candidate.ID] && !handledConcurrent[candidate.ID] {
					handledConcurrent[candidate.ID] = true
					group = append(group, candidate)
				}
			}
			groupReports, after, err := r.runConcurrentSteps(ctx, scenario, group, tables)
			report.Steps = append(report.Steps, groupReports...)
			if err != nil {
				report.Err = err
				break
			}
			before = after
			continue
		}
		stepReport := StepReport{
			StepID:     step.ID,
			Operation:  step.Operation,
			WantStatus: step.Then.Response.Status,
		}
		req, err := r.BuildRequest(ctx, scenario, step)
		if err != nil {
			stepReport.Errors = append(stepReport.Errors, err.Error())
			report.Steps = append(report.Steps, stepReport)
			continue
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			stepReport.Errors = append(stepReport.Errors, "request: "+err.Error())
			report.Steps = append(report.Steps, stepReport)
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			stepReport.Errors = append(stepReport.Errors, "read body: "+readErr.Error())
		}
		stepReport.Status = resp.StatusCode
		if resp.StatusCode != step.Then.Response.Status {
			stepReport.Errors = append(stepReport.Errors, fmt.Sprintf("status = %d, want %d", resp.StatusCode, step.Then.Response.Status))
		}
		for name, want := range step.Then.Response.Headers {
			if got := resp.Header.Get(name); fmt.Sprint(want) != got {
				stepReport.Errors = append(stepReport.Errors, fmt.Sprintf("header %s = %q, want %v", name, got, want))
			}
		}
		if hasValue(step.Then.Response.Body) {
			var actual any
			if len(body) == 0 {
				stepReport.Errors = append(stepReport.Errors, "response body is empty")
			} else if err := json.Unmarshal(body, &actual); err != nil {
				stepReport.Errors = append(stepReport.Errors, "response body is not JSON: "+err.Error())
			} else {
				for _, path := range step.Then.Response.IgnoreFields {
					removeJSONPath(actual, path)
					removeJSONPath(step.Then.Response.Body, path)
				}
				if !equalJSON(actual, step.Then.Response.Body) {
					stepReport.Errors = append(stepReport.Errors, fmt.Sprintf("response body mismatch: got %s", string(body)))
				}
			}
		}
		after, err := r.Store.Snapshot(ctx, tables)
		if err != nil {
			stepReport.Errors = append(stepReport.Errors, "snapshot: "+err.Error())
			report.Steps = append(report.Steps, stepReport)
			report.Err = fmt.Errorf("snapshot after step %s: %w", step.ID, err)
			break
		}
		diff := DiffSnapshots(before, after)
		stepReport.Diff = diff
		stepReport.Errors = append(stepReport.Errors, assertDB(diff, step.Then.DB)...)
		if len(step.Then.Events) > 0 {
			stepReport.Warnings = append(stepReport.Warnings, fmt.Sprintf("events %v are not observable by this runner", step.Then.Events))
		}
		before = after
		report.Steps = append(report.Steps, stepReport)
	}
	return report
}

// runConcurrentSteps 在同一屏障后并发发起一组请求，只断言各自响应；
// 并发步骤不计算逐步 DB 差异，组后的顺序步骤以下一次 Snapshot 为基线。
func (r *Runner) runConcurrentSteps(ctx context.Context, scenario Scenario, steps []Step, tables []string) ([]StepReport, map[string][]map[string]any, error) {
	reports := make([]StepReport, len(steps))
	type outcome struct {
		idx  int
		resp *http.Response
		body []byte
		err  error
	}
	results := make(chan outcome, len(steps))
	var wg sync.WaitGroup
	for i, step := range steps {
		reports[i] = StepReport{
			StepID:     step.ID,
			Operation:  step.Operation,
			WantStatus: step.Then.Response.Status,
		}
		req, err := r.BuildRequest(ctx, scenario, step)
		if err != nil {
			reports[i].Errors = append(reports[i].Errors, err.Error())
			continue
		}
		wg.Add(1)
		go func(i int, req *http.Request) {
			defer wg.Done()
			resp, err := r.Client.Do(req)
			if err != nil {
				results <- outcome{idx: i, err: fmt.Errorf("request: %w", err)}
				return
			}
			body, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			results <- outcome{idx: i, resp: resp, body: body, err: readErr}
		}(i, req)
	}
	wg.Wait()
	close(results)
	for result := range results {
		step := steps[result.idx]
		stepReport := &reports[result.idx]
		if result.resp == nil {
			if result.err != nil {
				stepReport.Errors = append(stepReport.Errors, result.err.Error())
			}
			continue
		}
		if result.err != nil {
			stepReport.Errors = append(stepReport.Errors, "read body: "+result.err.Error())
		}
		stepReport.Status = result.resp.StatusCode
		if result.resp.StatusCode != step.Then.Response.Status {
			stepReport.Errors = append(stepReport.Errors, fmt.Sprintf("status = %d, want %d", result.resp.StatusCode, step.Then.Response.Status))
		}
		for name, want := range step.Then.Response.Headers {
			if got := result.resp.Header.Get(name); fmt.Sprint(want) != got {
				stepReport.Errors = append(stepReport.Errors, fmt.Sprintf("header %s = %q, want %v", name, got, want))
			}
		}
		if hasValue(step.Then.Response.Body) {
			var actual any
			if len(result.body) == 0 {
				stepReport.Errors = append(stepReport.Errors, "response body is empty")
			} else if err := json.Unmarshal(result.body, &actual); err != nil {
				stepReport.Errors = append(stepReport.Errors, "response body is not JSON: "+err.Error())
			} else {
				for _, path := range step.Then.Response.IgnoreFields {
					removeJSONPath(actual, path)
					removeJSONPath(step.Then.Response.Body, path)
				}
				if !equalJSON(actual, step.Then.Response.Body) {
					stepReport.Errors = append(stepReport.Errors, fmt.Sprintf("response body mismatch: got %s", string(result.body)))
				}
			}
		}
		if len(step.Then.Events) > 0 {
			stepReport.Warnings = append(stepReport.Warnings, fmt.Sprintf("events %v are not observable by this runner", step.Then.Events))
		}
	}
	after, err := r.Store.Snapshot(ctx, tables)
	if err != nil {
		return reports, nil, fmt.Errorf("snapshot after concurrent steps: %w", err)
	}
	return reports, after, nil
}

func (r *Runner) BuildRequest(ctx context.Context, scenario Scenario, step Step) (*http.Request, error) {
	path := step.HTTP.Path
	for name, value := range step.When.Path {
		path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(fmt.Sprint(value)))
	}
	u, err := url.Parse(strings.TrimRight(r.BaseURL, "/") + path)
	if err != nil {
		return nil, fmt.Errorf("url: %w", err)
	}
	q := u.Query()
	for name, value := range step.When.Query {
		q.Set(name, fmt.Sprint(value))
	}
	u.RawQuery = q.Encode()
	var body io.Reader
	if step.When.Body != nil {
		b, err := json.Marshal(step.When.Body)
		if err != nil {
			return nil, fmt.Errorf("body: %w", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, strings.ToUpper(step.HTTP.Method), u.String(), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range step.When.Headers {
		req.Header.Set(name, fmt.Sprint(value))
	}
	clock := step.Clock
	if clock == "" {
		clock = scenario.Given.Clock
	}
	req.Header.Set("X-Acceptance-Clock", clock)
	req.Header.Set("X-Acceptance-Id-Seq", joinInts(scenario.Given.IDSeq))
	req.Header.Set("X-Acceptance-Anonymous", fmt.Sprint(scenario.Actor.Anonymous))
	if scenario.Actor.AccountID > 0 {
		req.Header.Set("X-Acceptance-Account-ID", fmt.Sprint(scenario.Actor.AccountID))
	}
	if len(scenario.Actor.Permissions) > 0 {
		req.Header.Set("X-Acceptance-Permissions", strings.Join(scenario.Actor.Permissions, ","))
	}
	if scenario.Given.Request.IP != "" {
		req.Header.Set("X-Acceptance-Request-IP", scenario.Given.Request.IP)
	}
	if scenario.Given.Request.DeviceID != "" {
		req.Header.Set("X-Acceptance-Device-ID", scenario.Given.Request.DeviceID)
	}
	if scenario.Given.Request.Location != "" {
		req.Header.Set("X-Acceptance-Request-Location", scenario.Given.Request.Location)
	}
	if len(step.Faults) > 0 {
		req.Header.Set("X-Acceptance-Faults", strings.Join(step.Faults, ","))
	}
	if scenario.Given.Request.Operator != "" {
		req.Header.Set("X-Acceptance-Operator", scenario.Given.Request.Operator)
	}
	return req, nil
}

// DiffSnapshots 按主键 id 计算三张表的增删改。
func DiffSnapshots(before, after map[string][]map[string]any) Diff {
	out := Diff{Added: map[string][]map[string]any{}, Changed: map[string][]ChangedRow{}, Removed: map[string][]map[string]any{}}
	seen := map[string]bool{}
	for table := range before {
		seen[table] = true
	}
	for table := range after {
		seen[table] = true
	}
	for table := range seen {
		b := rowsByKey(before[table])
		a := rowsByKey(after[table])
		for key, row := range a {
			old, ok := b[key]
			if !ok {
				out.Added[table] = append(out.Added[table], row)
				continue
			}
			if set := changedSet(old, row); len(set) > 0 {
				out.Changed[table] = append(out.Changed[table], ChangedRow{Table: table, Key: parseKey(key), Set: set})
			}
		}
		for key, row := range b {
			if _, ok := a[key]; !ok {
				out.Removed[table] = append(out.Removed[table], row)
			}
		}
		sortRows(out.Added[table])
		sortRows(out.Removed[table])
		sortChanged(out.Changed[table])
	}
	return out
}

func assertDB(diff Diff, want DBExpect) []string {
	var errs []string
	diff = filterDiff(diff, want.IgnoreColumns)
	want = filterExpected(want)
	if want.Unchanged != "strict" {
		errs = append(errs, "then.db.unchanged must be strict")
	}
	if got := canonicalRows(diff.Added); !reflect.DeepEqual(got, canonicalRows(want.Added)) {
		errs = append(errs, fmt.Sprintf("db.added mismatch: got %v, want %v", diff.Added, want.Added))
	}
	if got := removedKeys(diff.Removed); !reflect.DeepEqual(got, removedKeys(want.Removed)) {
		errs = append(errs, fmt.Sprintf("db.removed mismatch: got %v, want %v", diff.Removed, want.Removed))
	}
	if got := canonicalChanged(diff.Changed); !reflect.DeepEqual(got, canonicalChanged(expectChanged(want.Changed))) {
		errs = append(errs, fmt.Sprintf("db.changed mismatch: got %v, want %v", diff.Changed, want.Changed))
	}
	return errs
}

func filterDiff(diff Diff, ignore map[string][]string) Diff {
	if len(ignore) == 0 {
		return diff
	}
	out := Diff{Added: map[string][]map[string]any{}, Changed: map[string][]ChangedRow{}, Removed: diff.Removed}
	for table, rows := range diff.Added {
		columns := columnSet(ignore[table])
		filtered := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			filtered = append(filtered, dropColumns(row, columns))
		}
		out.Added[table] = filtered
	}
	for table, rows := range diff.Changed {
		columns := columnSet(ignore[table])
		for _, row := range rows {
			set := dropColumns(row.Set, columns)
			if len(set) == 0 {
				continue
			}
			out.Changed[table] = append(out.Changed[table], ChangedRow{Table: table, Key: row.Key, Set: set})
		}
	}
	return out
}

func filterExpected(want DBExpect) DBExpect {
	if len(want.IgnoreColumns) == 0 {
		return want
	}
	out := want
	out.Added = map[string][]map[string]any{}
	for table, rows := range want.Added {
		columns := columnSet(want.IgnoreColumns[table])
		for _, row := range rows {
			out.Added[table] = append(out.Added[table], dropColumns(row, columns))
		}
	}
	out.Changed = map[string][]map[string]any{}
	for table, rows := range want.Changed {
		columns := columnSet(want.IgnoreColumns[table])
		for _, row := range rows {
			item := map[string]any{}
			for key, value := range row {
				item[key] = value
			}
			if set := asMap(item["set"]); set != nil {
				item["set"] = dropColumns(set, columns)
			}
			out.Changed[table] = append(out.Changed[table], item)
		}
	}
	return out
}

func columnSet(columns []string) map[string]bool {
	out := map[string]bool{}
	for _, column := range columns {
		out[column] = true
	}
	return out
}

func dropColumns(row map[string]any, columns map[string]bool) map[string]any {
	if len(columns) == 0 {
		return row
	}
	out := map[string]any{}
	for key, value := range row {
		if !columns[key] {
			out[key] = value
		}
	}
	return out
}

func expectChanged(rows map[string][]map[string]any) map[string][]ChangedRow {
	out := map[string][]ChangedRow{}
	for table, items := range rows {
		for _, item := range items {
			key, _ := item["key"].(map[string]any)
			set, _ := item["set"].(map[string]any)
			out[table] = append(out[table], ChangedRow{Table: table, Key: key, Set: set})
		}
	}
	return out
}

func rowsByKey(rows []map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, row := range rows {
		out[keyString(row)] = row
	}
	return out
}

func keyString(row map[string]any) string {
	key := parseKey(row["id"])
	return canonicalString(key)
}

func parseKey(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{"id": v}
}

func changedSet(before, after map[string]any) map[string]any {
	set := map[string]any{}
	for key, value := range after {
		if key == "id" {
			continue
		}
		if !equalJSON(value, before[key]) {
			set[key] = value
		}
	}
	return set
}

func canonicalRows(rows map[string][]map[string]any) map[string][]string {
	out := map[string][]string{}
	for table, items := range rows {
		for _, row := range items {
			out[table] = append(out[table], canonicalString(row))
		}
		sort.Strings(out[table])
	}
	return out
}

func removedKeys(rows map[string][]map[string]any) map[string][]string {
	out := map[string][]string{}
	for table, items := range rows {
		for _, row := range items {
			key := row
			if k, ok := row["key"].(map[string]any); ok {
				key = k
			}
			out[table] = append(out[table], canonicalString(key))
		}
		sort.Strings(out[table])
	}
	return out
}

func canonicalChanged(rows map[string][]ChangedRow) map[string][]string {
	out := map[string][]string{}
	for table, items := range rows {
		for _, item := range items {
			out[table] = append(out[table], canonicalString(map[string]any{"key": item.Key, "set": item.Set}))
		}
		sort.Strings(out[table])
	}
	return out
}

func sortRows(rows []map[string]any) {
	sort.Slice(rows, func(i, j int) bool { return keyString(rows[i]) < keyString(rows[j]) })
}

func sortChanged(rows []ChangedRow) {
	sort.Slice(rows, func(i, j int) bool { return canonicalString(rows[i].Key) < canonicalString(rows[j].Key) })
}

// removeJSONPath 删除点分路径（如 data.tokens.access_token）指向的对象字段。
// 路径不存在时静默跳过；checker 已保证路径在响应 schema 中合法。
func removeJSONPath(value any, path string) {
	segments := strings.Split(path, ".")
	current := value
	for i, segment := range segments {
		obj, ok := current.(map[string]any)
		if !ok {
			return
		}
		if i == len(segments)-1 {
			delete(obj, segment)
			return
		}
		current = obj[segment]
	}
}

func equalJSON(a, b any) bool {
	return canonicalString(a) == canonicalString(b)
}

func canonicalString(v any) string {
	b, err := json.Marshal(normalize(v))
	if err != nil {
		return fmt.Sprintf("%#v", v)
	}
	return string(b)
}

func normalize(v any) any {
	switch value := v.(type) {
	case time.Time:
		return value.UTC().Format(time.RFC3339Nano)
	case []byte:
		return string(value)
	case map[string]any:
		out := map[string]any{}
		for k, child := range value {
			out[k] = normalize(child)
		}
		return out
	case map[any]any:
		out := map[string]any{}
		for k, child := range value {
			out[fmt.Sprint(k)] = normalize(child)
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, child := range value {
			out[i] = normalize(child)
		}
		return out
	}
	return v
}

func scenarioTables(scenario Scenario) []string {
	set := map[string]bool{}
	for table := range scenario.Given.DB {
		set[table] = true
	}
	for _, step := range scenario.Steps {
		for table := range step.Then.DB.Added {
			set[table] = true
		}
		for table := range step.Then.DB.Changed {
			set[table] = true
		}
		for table := range step.Then.DB.Removed {
			set[table] = true
		}
	}
	out := make([]string, 0, len(set))
	for table := range set {
		out = append(out, table)
	}
	sort.Strings(out)
	return out
}

func joinInts(values []int64) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = fmt.Sprint(value)
	}
	return strings.Join(parts, ",")
}

// ParseManifest 解析 gen-scenarios 生成的 http.yaml。
func ParseManifest(data []byte) (Manifest, error) {
	var raw rawManifest
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return Manifest{}, err
	}
	out := Manifest{}
	for _, item := range raw.Scenarios {
		sc := Scenario{ID: item.ID, Flow: item.Flow, Pending: item.Pending, Actor: item.Actor, Given: item.Given, Concurrency: item.Concurrency}
		for _, rawStep := range item.Steps {
			when := asMap(rawStep.Scenario["when"])
			then := asMap(rawStep.Scenario["then"])
			sc.Steps = append(sc.Steps, Step{
				ID:        rawStep.ID,
				Operation: rawStep.Operation,
				Rules:     rawStep.Rules,
				Faults:    rawStep.Faults,
				Clock:     stringValue(rawStep.Scenario["clock"]),
				HTTP:      rawStep.HTTP,
				When: When{
					Path:    asMap(when["path"]),
					Query:   asMap(when["query"]),
					Headers: asMap(when["headers"]),
					Body:    when["body"],
				},
				Then: parseThen(then),
			})
		}
		out.Scenarios = append(out.Scenarios, sc)
	}
	return out, nil
}

type rawManifest struct {
	Scenarios []rawScenario `yaml:"scenarios"`
}

type rawScenario struct {
	ID          string    `yaml:"id"`
	Flow        string    `yaml:"flow"`
	Pending     bool      `yaml:"pending"`
	Actor       Actor     `yaml:"actor"`
	Given       Given     `yaml:"given"`
	Steps       []rawStep `yaml:"steps"`
	Concurrency []string  `yaml:"concurrency"`
}

type rawStep struct {
	ID        string         `yaml:"id"`
	Operation string         `yaml:"operation"`
	Rules     []string       `yaml:"rules"`
	Faults    []string       `yaml:"faults"`
	HTTP      HTTPInfo       `yaml:"http"`
	Scenario  map[string]any `yaml:"scenario"`
}

func parseThen(m map[string]any) Then {
	response := asMap(m["response"])
	db := asMap(m["db"])
	return Then{
		Response: Response{
			Status:       intValue(response["status"]),
			Headers:      asMap(response["headers"]),
			Body:         response["body"],
			IgnoreFields: stringList(response["ignore_fields"]),
		},
		DB: DBExpect{
			Added:         asRows(db["added"]),
			Changed:       asRows(db["changed"]),
			Removed:       asRows(db["removed"]),
			IgnoreColumns: asStringListMap(db["ignore_columns"]),
			Unchanged:     stringValue(db["unchanged"]),
		},
		Events: stringList(m["events"]),
	}
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asStringListMap(v any) map[string][]string {
	out := map[string][]string{}
	for key, raw := range asMap(v) {
		for _, item := range asList(raw) {
			if value, ok := item.(string); ok && value != "" {
				out[key] = append(out[key], value)
			}
		}
	}
	return out
}

func asRows(v any) map[string][]map[string]any {
	out := map[string][]map[string]any{}
	for table, raw := range asMap(v) {
		rows := []map[string]any{}
		for _, item := range asList(raw) {
			if row, ok := item.(map[string]any); ok {
				rows = append(rows, row)
			}
		}
		out[table] = rows
	}
	return out
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func intValue(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func stringList(v any) []string {
	out := []string{}
	for _, raw := range asList(v) {
		if s, ok := raw.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func hasValue(v any) bool {
	return v != nil
}
