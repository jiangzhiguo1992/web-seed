// Package serviceplan 分析 biz.services 的执行链：事务开启/继承/关闭与生成型 mount。
// checker 与 gen-graph 共用这份纯分析，避免两边各自推导产生漂移。
package serviceplan

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

const (
	TxNone           = "none"
	TxClose          = "close"
	TxRead           = "read"
	TxReadShared     = "read_shared"
	TxWrite          = "write"
	TxWriteExclusive = "write_exclusive"
)

// TxValues 是 query.tx 的唯一枚举顺序。
var TxValues = []string{TxRead, TxWrite, TxReadShared, TxWriteExclusive, TxClose, TxNone}

// IsOpenTx 报告 tx 是否开启一种事务。
func IsOpenTx(tx string) bool {
	switch tx {
	case TxRead, TxWrite, TxReadShared, TxWriteExclusive:
		return true
	}
	return false
}

// IsReadOnlyTx 报告事务类型是否禁止写入。
func IsReadOnlyTx(tx string) bool {
	return tx == TxRead || tx == TxReadShared
}

// Document 是一份 biz.services.<file> 契约。
type Document struct {
	FileID string
	Rel    string
	Doc    map[string]any
}

// Mount 是 biz.services 文件顶部的生成型挂载摘要。
type Mount struct {
	Name         string
	Handlers     []string
	Publics      []string
	Internals    []string
	Transactions [][]string
	Crons        []string
	Queues       []string
}

// Issue 是事务分析发现的问题；checker 负责转成带规则 ID 的错误。
type Issue struct {
	Rule    string
	Rel     string
	Message string
}

// Result 是全部服务的分析结果。
type Result struct {
	// Mounts 以文件 ID 为键，值始终是非 nil 切片。
	Mounts map[string]Mount
	Issues []Issue
}

type serviceDef struct {
	fileID string
	rel    string
	id     string
	kind   string
	steps  []stepDef
}

type stepDef struct {
	fullID    string
	kind      string
	query     string
	tx        string
	service   string
	queue     string
	cron      string
	gotoStep  string
	whenGotos []string
	asyncOpen bool
	asyncWait bool
	asyncGoto string
}

type txState struct {
	tx     string
	active []string
	chains [][]string
}

type outcome struct {
	state  txState
	issues []Issue
}

type analyzer struct {
	services    map[string]*serviceDef
	order       []string
	stepFiles   map[string]string
	queryWrites map[string]bool
	memo        map[memoKey][]outcome
}

type memoKey struct {
	service string
	index   int
	state   string
	stack   string
}

// Analyze 计算每个文件的 mount，并校验所有可达事务开启/继承/关闭语义。
// queryWrites 只记录真实写表的 query；为 nil 时跳过只读事务的写检查（gen-graph 只需推导 mount）。
func Analyze(docs []Document, queryWrites map[string]bool) *Result {
	a := &analyzer{
		services:    map[string]*serviceDef{},
		stepFiles:   map[string]string{},
		queryWrites: queryWrites,
		memo:        map[memoKey][]outcome{},
	}
	result := &Result{Mounts: map[string]Mount{}}
	for _, doc := range docs {
		fileID := doc.FileID
		if fileID == "" {
			fileID = stringValue(doc.Doc["id"])
		}
		mountDoc, _ := asMap(doc.Doc["mount"])
		mount := Mount{
			Name:         stringValue(mountDoc["name"]),
			Handlers:     []string{},
			Publics:      []string{},
			Internals:    []string{},
			Transactions: [][]string{},
			Crons:        []string{},
			Queues:       []string{},
		}
		result.Mounts[fileID] = mount
		for _, rawService := range asList(doc.Doc["services"]) {
			service, _ := asMap(rawService)
			name := stringValue(service["id"])
			if name == "" {
				continue
			}
			id := contractid.ServiceID(fileID, name)
			def := &serviceDef{fileID: fileID, rel: doc.Rel, id: id, kind: stringValue(service["kind"])}
			for _, rawStep := range asList(service["steps"]) {
				step, _ := asMap(rawStep)
				localID := stringValue(step["id"])
				if localID == "" {
					continue
				}
				fullID := contractid.PathID(id, "steps", localID)
				def.steps = append(def.steps, parseStep(fullID, step))
				a.stepFiles[fullID] = fileID
			}
			a.services[id] = def
			a.order = append(a.order, id)
		}
	}
	sort.Strings(a.order)
	for _, id := range a.order {
		svc := a.services[id]
		m := result.Mounts[svc.fileID]
		switch svc.kind {
		case "protocol":
			m.Handlers = append(m.Handlers, id)
		case "public":
			m.Publics = append(m.Publics, id)
		case "internal":
			m.Internals = append(m.Internals, id)
		}
		for _, step := range svc.steps {
			switch step.kind {
			case "queue":
				if step.queue != "" {
					m.Queues = append(m.Queues, contractid.QueueID(step.queue))
				}
			case "cron_start", "cron_stop":
				if step.cron != "" {
					m.Crons = append(m.Crons, contractid.CronID(step.cron))
				}
			}
		}
		m.Handlers = uniqueSorted(m.Handlers)
		m.Publics = uniqueSorted(m.Publics)
		m.Internals = uniqueSorted(m.Internals)
		m.Crons = uniqueSorted(m.Crons)
		m.Queues = uniqueSorted(m.Queues)
		result.Mounts[svc.fileID] = m
	}

	calledByService := map[string]bool{}
	for _, id := range a.order {
		for _, step := range a.services[id].steps {
			if step.kind == "service" && step.service != "" {
				calledByService[step.service] = true
			}
		}
	}
	var issues []Issue
	issueSeen := map[string]bool{}
	addIssue := func(issue Issue) {
		key := issue.Rule + "\x00" + issue.Rel + "\x00" + issue.Message
		if issueSeen[key] {
			return
		}
		issueSeen[key] = true
		issues = append(issues, issue)
	}
	chainSeen := map[string]bool{}
	for _, id := range a.order {
		svc := a.services[id]
		if svc.kind == "internal" && calledByService[id] {
			continue // 只作为调用链中间节点校验；独立入口才从空事务开始
		}
		outs := a.runService(id, txState{}, map[string]bool{})
		for _, out := range outs {
			for _, issue := range out.issues {
				addIssue(issue)
			}
			if out.state.tx != "" {
				openedAt := ""
				if len(out.state.active) > 0 {
					openedAt = out.state.active[0]
				}
				addIssue(Issue{Rule: "service-transaction", Rel: svc.rel, Message: "transaction " + out.state.tx + " opened at " + openedAt + " is not closed by a query with tx: close before service ends"})
			}
			for _, chain := range out.state.chains {
				if len(chain) == 0 {
					continue
				}
				fileID := a.stepFiles[chain[0]]
				if fileID == "" {
					continue
				}
				key := fileID + "\x00" + strings.Join(chain, "\x00")
				if chainSeen[key] {
					continue
				}
				chainSeen[key] = true
				m := result.Mounts[fileID]
				m.Transactions = append(m.Transactions, append([]string{}, chain...))
				result.Mounts[fileID] = m
			}
		}
	}
	for fileID, mount := range result.Mounts {
		sort.Slice(mount.Transactions, func(i, j int) bool {
			return strings.Join(mount.Transactions[i], "\x00") < strings.Join(mount.Transactions[j], "\x00")
		})
		result.Mounts[fileID] = mount
	}
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Rel != issues[j].Rel {
			return issues[i].Rel < issues[j].Rel
		}
		return issues[i].Message < issues[j].Message
	})
	result.Issues = issues
	return result
}

func parseStep(fullID string, step map[string]any) stepDef {
	def := stepDef{
		fullID:   fullID,
		kind:     stringValue(step["kind"]),
		service:  stringValue(step["service"]),
		queue:    stringValue(step["queue"]),
		cron:     stringValue(step["cron"]),
		gotoStep: stringValue(step["goto"]),
	}
	if query, ok := asMap(step["query"]); ok {
		def.query = stringValue(query["ref"])
		def.tx = stringValue(query["tx"])
	}
	for _, rawWhen := range asList(step["when"]) {
		when, _ := asMap(rawWhen)
		if target := stringValue(when["goto"]); target != "" {
			def.whenGotos = append(def.whenGotos, target)
		}
	}
	if async, ok := asMap(step["async"]); ok {
		def.asyncOpen, _ = async["open"].(bool)
		def.asyncWait = true
		if wait, ok := async["wait"].(bool); ok {
			def.asyncWait = wait
		}
		def.asyncGoto = stringValue(async["goto"])
	}
	return def
}

func (a *analyzer) runService(serviceID string, state txState, stack map[string]bool) []outcome {
	svc := a.services[serviceID]
	if svc == nil || len(svc.steps) == 0 {
		return []outcome{{state: state}}
	}
	if stack[serviceID] {
		return []outcome{{state: state}}
	}
	nextStack := make(map[string]bool, len(stack)+1)
	for id, ok := range stack {
		nextStack[id] = ok
	}
	nextStack[serviceID] = true
	return a.runStep(svc, 0, state, nextStack)
}

func (a *analyzer) runStep(svc *serviceDef, index int, state txState, stack map[string]bool) []outcome {
	if index < 0 || index >= len(svc.steps) {
		return []outcome{{state: state}}
	}
	key := memoKey{service: svc.id, index: index, state: stateKey(state), stack: stackKey(stack)}
	if cached, ok := a.memo[key]; ok {
		return cloneOutcomes(cached)
	}
	step := svc.steps[index]
	state = cloneState(state)
	var issues []Issue
	if step.kind == "query" {
		var stepIssues []Issue
		state, stepIssues = a.applyQueryTx(svc, step, state)
		issues = append(issues, stepIssues...)
	}
	if step.kind == "service" && step.service != "" {
		if _, ok := a.services[step.service]; ok {
			var out []outcome
			for _, child := range a.runService(step.service, state, stack) {
				combined := appendOutcomeIssues(outcome{state: child.state}, issues)
				combined.issues = append(combined.issues, child.issues...)
				for _, next := range a.follow(svc, step, combined.state, stack) {
					next.issues = append(combined.issues, next.issues...)
					out = append(out, next)
				}
			}
			result := dedupeOutcomes(out)
			a.memo[key] = cloneOutcomes(result)
			return result
		}
	}
	out := a.follow(svc, step, state, stack)
	for i := range out {
		out[i].issues = append(append([]Issue{}, issues...), out[i].issues...)
	}
	result := dedupeOutcomes(out)
	a.memo[key] = cloneOutcomes(result)
	return result
}

func appendOutcomeIssues(out outcome, issues []Issue) outcome {
	out.issues = append(out.issues, issues...)
	return out
}

func (a *analyzer) follow(svc *serviceDef, step stepDef, state txState, stack map[string]bool) []outcome {
	targets := []string{}
	if step.gotoStep != "" {
		targets = append(targets, step.gotoStep)
	}
	if step.kind == "when" {
		targets = append(targets, step.whenGotos...)
	}
	if step.asyncOpen {
		if step.asyncWait {
			if step.asyncGoto != "" {
				targets = append(targets, step.asyncGoto)
			}
		} else {
			if step.asyncGoto == "" {
				targets = append(targets, "$end")
			} else {
				targets = append(targets, step.asyncGoto)
			}
		}
	}
	targets = uniqueSorted(targets)
	if len(targets) == 0 {
		return []outcome{{state: state}}
	}
	index := map[string]int{}
	for i, candidate := range svc.steps {
		local := candidate.fullID[strings.LastIndex(candidate.fullID, ".")+1:]
		index[local] = i
	}
	var out []outcome
	for _, target := range targets {
		if target == "$end" {
			out = append(out, outcome{state: state})
			continue
		}
		next, ok := index[target]
		if !ok || next <= a.stepPosition(svc, step.fullID) {
			continue // 跳转错误由 checker 的结构校验报告
		}
		out = append(out, a.runStep(svc, next, state, stack)...)
	}
	if len(out) == 0 {
		out = append(out, outcome{state: state})
	}
	return dedupeOutcomes(out)
}

func (a *analyzer) stepPosition(svc *serviceDef, fullID string) int {
	for i, step := range svc.steps {
		if step.fullID == fullID {
			return i
		}
	}
	return -1
}

func (a *analyzer) applyQueryTx(svc *serviceDef, step stepDef, state txState) (txState, []Issue) {
	var issues []Issue
	write := a.queryWrites != nil && a.queryWrites[step.query]
	tx := step.tx
	if tx == "" {
		tx = TxNone
	}
	switch {
	case tx == TxNone:
		if state.tx != "" {
			state.active = append(state.active, step.fullID)
			if IsReadOnlyTx(state.tx) && write {
				issues = append(issues, Issue{Rule: "service-transaction", Rel: svc.rel, Message: "write query " + step.query + " at step " + step.fullID + " cannot run inside read-only transaction " + state.tx})
			}
		}
	case tx == TxClose:
		if state.tx == "" {
			issues = append(issues, Issue{Rule: "service-transaction", Rel: svc.rel, Message: "step " + step.fullID + " closes a transaction when none is active"})
			break
		}
		if IsReadOnlyTx(state.tx) && write {
			issues = append(issues, Issue{Rule: "service-transaction", Rel: svc.rel, Message: "write query " + step.query + " at step " + step.fullID + " cannot run inside read-only transaction " + state.tx})
		}
		state.active = append(state.active, step.fullID)
		state.chains = append(state.chains, append([]string{}, state.active...))
		state.tx = ""
		state.active = nil
	case IsOpenTx(tx):
		if state.tx == "" {
			state.tx = tx
			state.active = []string{step.fullID}
		} else if state.tx == tx {
			state.active = append(state.active, step.fullID)
		} else {
			issues = append(issues, Issue{Rule: "service-transaction", Rel: svc.rel, Message: "step " + step.fullID + " declares tx=" + tx + " inside active transaction " + state.tx + "; only the same tx type can be inherited, or use tx: close"})
			return state, issues
		}
		if IsReadOnlyTx(state.tx) && write {
			issues = append(issues, Issue{Rule: "service-transaction", Rel: svc.rel, Message: "write query " + step.query + " at step " + step.fullID + " cannot run inside read-only transaction " + state.tx})
		}
	default:
		issues = append(issues, Issue{Rule: "service-transaction", Rel: svc.rel, Message: "step " + step.fullID + " has unknown query tx " + tx})
	}
	return state, issues
}

func cloneState(state txState) txState {
	out := txState{tx: state.tx, active: append([]string{}, state.active...)}
	out.chains = make([][]string, 0, len(state.chains))
	for _, chain := range state.chains {
		out.chains = append(out.chains, append([]string{}, chain...))
	}
	return out
}

func stateKey(state txState) string {
	b, _ := json.Marshal([]any{state.tx, state.active, state.chains})
	return string(b)
}

func stackKey(stack map[string]bool) string {
	keys := make([]string, 0, len(stack))
	for id, ok := range stack {
		if ok {
			keys = append(keys, id)
		}
	}
	sort.Strings(keys)
	return strings.Join(keys, "\x00")
}

func cloneOutcomes(items []outcome) []outcome {
	out := make([]outcome, 0, len(items))
	for _, item := range items {
		out = append(out, outcome{
			state:  cloneState(item.state),
			issues: append([]Issue{}, item.issues...),
		})
	}
	return out
}

func outcomeKey(out outcome) string {
	b, _ := json.Marshal([]any{out.state.tx, out.state.active, out.state.chains, out.issues})
	return string(b)
}

func dedupeOutcomes(items []outcome) []outcome {
	seen := map[string]bool{}
	out := make([]outcome, 0, len(items))
	for _, item := range items {
		key := outcomeKey(item)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	return out
}

func uniqueSorted(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	sort.Strings(items)
	out := items[:0]
	for _, item := range items {
		if item == "" || (len(out) > 0 && out[len(out)-1] == item) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func asMap(raw any) (map[string]any, bool) {
	value, ok := raw.(map[string]any)
	return value, ok
}

func asList(raw any) []any {
	value, _ := raw.([]any)
	return value
}

func stringValue(raw any) string {
	value, _ := raw.(string)
	return value
}
