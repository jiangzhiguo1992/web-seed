// Package stepclosure 计算 service step 的规则/错误闭包。
// checker 用它校验，gen-graph 用它写回派生条目，避免两套推导逻辑漂移。
package stepclosure

import (
	"fmt"
	"os"
	"sort"

	"go.yaml.in/yaml/v4"
)

// Sources 是各契约类型的文件列表；由调用方按 _meta targets 解析后传入。
type Sources struct {
	Services          []string
	Queries           []string
	Entities          []string
	Lifecycles        []string
	Tables            []string
	Queues            []string
	Crons             []string
	ExternalProtocols []string
}

// Model 是规则/错误闭包所需的契约事实。
type Model struct {
	Services         map[string]*Service
	QueryErrors      map[string]map[string]bool
	ConstraintErrors map[string]string
	Validations      map[string]string
	ProtocolErrors   map[string]map[string]bool
	QueueErrors      map[string]map[string]bool
	CronErrors       map[string]map[string]bool
	Actions          map[string]*Action
	Gates            map[string]*Gate
	Lifecycles       map[string]map[string]bool
	ActionStates     map[string]map[string]bool

	serviceErrors      map[string]map[string]bool
	serviceRules       map[string]map[string]bool
	stepErrors         map[string]map[string]bool
	stepRules          map[string]map[string]bool
	stepErrorProducers map[string]map[string]map[string]bool
	stepRuleProducers  map[string]map[string]map[string]bool
	queueConsumers     map[string][]string
	cronService        map[string]string
}

type Service struct {
	ID    string
	Steps []Step
}

type Step struct {
	ID             string
	Kind           string
	Query          string
	Service        string
	Protocol       string
	Queue          string
	Cron           string
	Lifecycles     []string
	Validations    []string
	DeclaredRules  []RuleRef
	DeclaredErrors []ErrorRef
}

type RuleRef struct {
	Rule    string
	Sources []string
}

type ErrorRef struct {
	Error   string
	Sources []string
}

type Action struct {
	Kind      string
	Lifecycle string
	States    map[string]bool
	Rules     map[string]bool
	Errors    map[string]bool
	Steps     []string
}

type Gate struct {
	Lifecycle string
}

// Load 解析文件并计算所有 service 的规则/错误闭包。
func Load(s Sources) (*Model, error) {
	m := &Model{
		Services:           map[string]*Service{},
		QueryErrors:        map[string]map[string]bool{},
		ConstraintErrors:   map[string]string{},
		Validations:        map[string]string{},
		ProtocolErrors:     map[string]map[string]bool{},
		QueueErrors:        map[string]map[string]bool{},
		CronErrors:         map[string]map[string]bool{},
		Actions:            map[string]*Action{},
		Gates:              map[string]*Gate{},
		Lifecycles:         map[string]map[string]bool{},
		ActionStates:       map[string]map[string]bool{},
		serviceErrors:      map[string]map[string]bool{},
		serviceRules:       map[string]map[string]bool{},
		stepErrors:         map[string]map[string]bool{},
		stepRules:          map[string]map[string]bool{},
		stepErrorProducers: map[string]map[string]map[string]bool{},
		stepRuleProducers:  map[string]map[string]map[string]bool{},
		queueConsumers:     map[string][]string{},
		cronService:        map[string]string{},
	}
	for _, file := range s.Tables {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["constraints"]) {
			c, _ := asMap(raw)
			id, _ := c["id"].(string)
			code, _ := c["on_violation"].(string)
			if id != "" && code != "" {
				m.ConstraintErrors[fileID+".constraints."+id] = code
			}
		}
	}
	for _, file := range s.Queries {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["queries"]) {
			q, _ := asMap(raw)
			id, _ := q["id"].(string)
			if id == "" {
				continue
			}
			errs := stringSet(asList(q["errors"]))
			for _, cid := range stringList(q["constraints"]) {
				if code := m.ConstraintErrors[cid]; code != "" {
					errs[code] = true
				}
			}
			m.QueryErrors[fileID+".queries."+id] = errs
		}
	}
	for _, file := range s.Entities {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["validation"]) {
			v, _ := asMap(raw)
			id, _ := v["id"].(string)
			code, _ := v["on_violation"].(string)
			if id != "" && code != "" {
				m.Validations[fileID+".validation."+id] = code
			}
		}
	}
	for _, file := range s.Lifecycles {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		statesObj, _ := asMap(doc["states"])
		states := stringSet(asList(statesObj["values"]))
		m.Lifecycles[fileID] = states
		final := stringSet(asList(statesObj["final"]))
		addAction := func(actionID, kind string, sourceStates []string, item map[string]any) {
			statesSet := map[string]bool{}
			for _, state := range sourceStates {
				statesSet[state] = true
			}
			a := &Action{Kind: kind, Lifecycle: fileID, States: statesSet, Rules: map[string]bool{}, Errors: map[string]bool{}, Steps: stringList(item["implemented_by"])}
			for _, rawReq := range asList(item["requires"]) {
				req, _ := asMap(rawReq)
				for _, rule := range stringList(req["rules"]) {
					a.Rules[rule] = true
				}
				if code, _ := req["on_violation"].(string); code != "" {
					a.Errors[code] = true
				}
			}
			m.Actions[actionID] = a
			m.ActionStates[actionID] = a.States
		}
		if create, ok := asMap(doc["create"]); ok {
			addAction(fileID+".create", "create", keys(states), create)
		}
		if destroy, ok := asMap(doc["destroy"]); ok {
			src := map[string]bool{}
			for state := range states {
				if !final[state] {
					src[state] = true
				}
			}
			addAction(fileID+".destroy", "destroy", keys(src), destroy)
		}
		for _, raw := range asList(doc["transitions"]) {
			tr, _ := asMap(raw)
			id, _ := tr["id"].(string)
			if id == "" {
				continue
			}
			addAction(fileID+".transitions."+id, "transitions", stringList(tr["from"]), tr)
		}
		for _, raw := range asList(doc["gates"]) {
			g, _ := asMap(raw)
			id, _ := g["id"].(string)
			if id == "" {
				continue
			}
			m.Gates[fileID+".gates."+id] = &Gate{Lifecycle: fileID}
		}
	}
	for _, file := range s.ExternalProtocols {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID := stringValue(doc["id"])
		for _, raw := range asList(doc["operations"]) {
			op, _ := asMap(raw)
			id := stringValue(op["id"])
			if id == "" {
				continue
			}
			errs := map[string]bool{}
			for _, rawErr := range asList(op["errors"]) {
				e, _ := asMap(rawErr)
				if code := stringValue(e["platform_error"]); code != "" {
					errs[code] = true
				}
			}
			m.ProtocolErrors[fileID+".operations."+id] = errs
		}
	}
	for _, file := range s.Queues {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		for _, raw := range asList(doc["queues"]) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if id == "" {
				continue
			}
			qid := "cap.queues.queues." + id
			for _, rawConsumer := range asList(item["consumers"]) {
				consumer, _ := asMap(rawConsumer)
				if service := stringValue(consumer["service"]); service != "" {
					m.queueConsumers[qid] = append(m.queueConsumers[qid], service)
				}
			}
		}
	}
	for _, file := range s.Crons {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		for _, raw := range asList(doc["crons"]) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if id != "" {
				m.cronService["cap.crons.crons."+id] = stringValue(item["service"])
			}
		}
	}
	for _, file := range s.Services {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["services"]) {
			svc, _ := asMap(raw)
			name, _ := svc["id"].(string)
			if name == "" {
				continue
			}
			id := fileID + ".services." + name
			service := &Service{ID: id}
			for _, rawStep := range asList(svc["steps"]) {
				st, _ := asMap(rawStep)
				queryRef := ""
				if query, ok := asMap(st["query"]); ok {
					queryRef = stringValue(query["ref"])
				}
				step := Step{
					ID:          stringValue(st["id"]),
					Kind:        stringValue(st["kind"]),
					Query:       queryRef,
					Service:     stringValue(st["service"]),
					Protocol:    stringValue(st["protocol"]),
					Queue:       stringValue(st["queue"]),
					Cron:        stringValue(st["cron"]),
					Validations: stringList(st["validations"]),
				}
				for _, rawLc := range asList(st["lifecycles"]) {
					if ref, ok := rawLc.(string); ok && ref != "" {
						step.Lifecycles = append(step.Lifecycles, ref)
					}
				}
				for _, rawRule := range asList(st["rules"]) {
					if rule, ok := asMap(rawRule); ok {
						step.DeclaredRules = append(step.DeclaredRules, RuleRef{Rule: stringValue(rule["rule"]), Sources: sourceList(rule["source"])})
					} else if rule, ok := rawRule.(string); ok && rule != "" {
						step.DeclaredRules = append(step.DeclaredRules, RuleRef{Rule: rule, Sources: []string{"self"}})
					}
				}
				for _, rawErr := range asList(st["errors"]) {
					if err, ok := asMap(rawErr); ok {
						step.DeclaredErrors = append(step.DeclaredErrors, ErrorRef{Error: stringValue(err["error"]), Sources: sourceList(err["sources"])})
					} else if code, ok := rawErr.(string); ok && code != "" {
						step.DeclaredErrors = append(step.DeclaredErrors, ErrorRef{Error: code, Sources: []string{"self"}})
					}
				}
				service.Steps = append(service.Steps, step)
			}
			m.Services[id] = service
		}
	}
	m.computeClosures()
	return m, nil
}

func (m *Model) computeClosures() {
	m.computeServiceErrorClosure()
	var ruleWalk func(string, map[string]bool) map[string]bool
	ruleWalk = func(id string, stack map[string]bool) map[string]bool {
		if cached, ok := m.serviceRules[id]; ok {
			return cached
		}
		if stack[id] {
			return map[string]bool{}
		}
		stack[id] = true
		out := map[string]bool{}
		svc := m.Services[id]
		if svc != nil {
			for _, step := range svc.Steps {
				for _, item := range step.DeclaredRules {
					if hasSelf(item.Sources) {
						out[item.Rule] = true
					}
				}
				for _, lc := range step.Lifecycles {
					if a := m.Actions[lc]; a != nil {
						for rule := range a.Rules {
							out[rule] = true
						}
					}
				}
				if step.Kind == "service" {
					for rule := range ruleWalk(step.Service, stack) {
						out[rule] = true
					}
				}
			}
		}
		delete(stack, id)
		m.serviceRules[id] = out
		return out
	}
	for id := range m.Services {
		ruleWalk(id, map[string]bool{})
	}
	m.computeStepClosures()
}

// computeServiceErrorClosure 计算包含 service/queue/cron/protocol 边的服务错误闭包。
// queue 继承全部消费者的错误，cron_start/cron_stop 继承 handler 的错误。
func (m *Model) computeServiceErrorClosure() {
	for id, svc := range m.Services {
		out := map[string]bool{}
		for _, step := range svc.Steps {
			for _, item := range step.DeclaredErrors {
				if hasSelf(item.Sources) {
					out[item.Error] = true
				}
			}
			for code := range m.QueryErrors[step.Query] {
				out[code] = true
			}
			for code := range m.ProtocolErrors[step.Protocol] {
				out[code] = true
			}
			for _, lc := range step.Lifecycles {
				if a := m.Actions[lc]; a != nil {
					for code := range a.Errors {
						out[code] = true
					}
				}
			}
			for _, vid := range step.Validations {
				if code := m.Validations[vid]; code != "" {
					out[code] = true
				}
			}
		}
		m.serviceErrors[id] = out
	}
	for changed := true; changed; {
		changed = false
		for id, svc := range m.Services {
			out := m.serviceErrors[id]
			for _, step := range svc.Steps {
				var targets []string
				switch step.Kind {
				case "service":
					targets = append(targets, step.Service)
				case "queue":
					targets = append(targets, m.queueConsumers[step.Queue]...)
				case "cron_start", "cron_stop":
					if sid := m.cronService[step.Cron]; sid != "" {
						targets = append(targets, sid)
					}
				}
				for _, target := range targets {
					for code := range m.serviceErrors[target] {
						if !out[code] {
							out[code] = true
							changed = true
						}
					}
				}
			}
		}
	}
	for qid, consumers := range m.queueConsumers {
		errs := map[string]bool{}
		for _, serviceID := range consumers {
			for code := range m.serviceErrors[serviceID] {
				errs[code] = true
			}
		}
		m.QueueErrors[qid] = errs
	}
	for cid, serviceID := range m.cronService {
		errs := map[string]bool{}
		for code := range m.serviceErrors[serviceID] {
			errs[code] = true
		}
		m.CronErrors[cid] = errs
	}
}

// computeStepClosures 在 service 闭包之上计算每个 step 的直接错误/规则集，
// 并把错误/规则归属到具体 step，供 source 精确到 step 的写回与校验使用。
func (m *Model) computeStepClosures() {
	for serviceID, svc := range m.Services {
		for _, step := range svc.Steps {
			stepID := serviceID + ".steps." + step.ID
			errs := map[string]bool{}
			for _, item := range step.DeclaredErrors {
				if hasSelf(item.Sources) {
					errs[item.Error] = true
				}
			}
			for code := range m.QueryErrors[step.Query] {
				errs[code] = true
			}
			for code := range m.ProtocolErrors[step.Protocol] {
				errs[code] = true
			}
			for code := range m.QueueErrors[step.Queue] {
				errs[code] = true
			}
			for code := range m.CronErrors[step.Cron] {
				errs[code] = true
			}
			if step.Kind == "service" {
				for code := range m.serviceErrors[step.Service] {
					errs[code] = true
				}
			}
			for _, lc := range step.Lifecycles {
				if a := m.Actions[lc]; a != nil {
					for code := range a.Errors {
						errs[code] = true
					}
				}
			}
			for _, vid := range step.Validations {
				if code := m.Validations[vid]; code != "" {
					errs[code] = true
				}
			}
			m.stepErrors[stepID] = errs

			rules := map[string]bool{}
			for _, item := range step.DeclaredRules {
				if hasSelf(item.Sources) {
					rules[item.Rule] = true
				}
			}
			for _, lc := range step.Lifecycles {
				if a := m.Actions[lc]; a != nil {
					for rule := range a.Rules {
						rules[rule] = true
					}
				}
			}
			if step.Kind == "service" {
				for rule := range m.serviceRules[step.Service] {
					rules[rule] = true
				}
			}
			m.stepRules[stepID] = rules

			for code := range errs {
				if m.stepErrorProducers[serviceID] == nil {
					m.stepErrorProducers[serviceID] = map[string]map[string]bool{}
				}
				if m.stepErrorProducers[serviceID][code] == nil {
					m.stepErrorProducers[serviceID][code] = map[string]bool{}
				}
				m.stepErrorProducers[serviceID][code][stepID] = true
			}
			for rule := range rules {
				if m.stepRuleProducers[serviceID] == nil {
					m.stepRuleProducers[serviceID] = map[string]map[string]bool{}
				}
				if m.stepRuleProducers[serviceID][rule] == nil {
					m.stepRuleProducers[serviceID][rule] = map[string]bool{}
				}
				m.stepRuleProducers[serviceID][rule][stepID] = true
			}
		}
	}
}

// LifecycleRefs 返回所有合法的生命周期动作/门禁 ID。
func (m *Model) LifecycleRefs() map[string]bool {
	out := map[string]bool{}
	for id := range m.Actions {
		out[id] = true
	}
	for id := range m.Gates {
		out[id] = true
	}
	return out
}

// ActionStatesByLifecycle 返回动作 ID -> lifecycle ID -> 来源状态集合。
func (m *Model) ActionStatesByLifecycle() map[string]map[string]map[string]bool {
	out := map[string]map[string]map[string]bool{}
	for id, action := range m.Actions {
		out[id] = map[string]map[string]bool{action.Lifecycle: action.States}
	}
	return out
}

// ActionRules 返回动作 ID -> requires 规则。
func (m *Model) ActionRules() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for id, action := range m.Actions {
		out[id] = action.Rules
	}
	return out
}

// RuleImplementations 返回规则的全部直接实现 step：
// service step 的自实现规则 + requires 该规则的 lifecycle 动作的 implemented_by step。
func (m *Model) RuleImplementations(ruleID string) []string {
	set := map[string]bool{}
	for serviceID, service := range m.Services {
		for _, step := range service.Steps {
			for _, ref := range step.DeclaredRules {
				if ref.Rule == ruleID && hasSelf(ref.Sources) {
					set[serviceID+".steps."+step.ID] = true
				}
			}
		}
	}
	for _, action := range m.Actions {
		if !action.Rules[ruleID] {
			continue
		}
		for _, step := range action.Steps {
			if step != "" {
				set[step] = true
			}
		}
	}
	return sortedSources(set)
}

// ActionErrors 返回动作 ID -> requires on_violation 错误。
func (m *Model) ActionErrors() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for id, action := range m.Actions {
		out[id] = action.Errors
	}
	return out
}

// GateLifecycles 返回 gate ID -> lifecycle ID。
func (m *Model) GateLifecycles() map[string]string {
	out := map[string]string{}
	for id, gate := range m.Gates {
		out[id] = gate.Lifecycle
	}
	return out
}

// ServiceErrors 返回 service 的完整错误集。
func (m *Model) ServiceErrors() map[string]map[string]bool { return m.serviceErrors }

// QueueErrorClosure 返回队列聚合的全部消费者错误集。
func (m *Model) QueueErrorClosure() map[string]map[string]bool { return m.QueueErrors }

// CronErrorClosure 返回 cron handler 的完整错误集。
func (m *Model) CronErrorClosure() map[string]map[string]bool { return m.CronErrors }

// ServiceRules 返回 service 的完整规则集。
func (m *Model) ServiceRules() map[string]map[string]bool { return m.serviceRules }

// StepErrors 返回 step 的直接错误集，key 是全限定 step ID。
func (m *Model) StepErrors() map[string]map[string]bool { return m.stepErrors }

// StepRules 返回 step 的直接规则集，key 是全限定 step ID。
func (m *Model) StepRules() map[string]map[string]bool { return m.stepRules }

// ExpectedRules 返回 step 必须携带的规则及可能来源。
func (m *Model) ExpectedRules(serviceID, stepID string) map[string]map[string]bool {
	step := m.step(serviceID, stepID)
	out := map[string]map[string]bool{}
	add := func(rule, source string) {
		if rule == "" || source == "" {
			return
		}
		if out[rule] == nil {
			out[rule] = map[string]bool{}
		}
		out[rule][source] = true
	}
	if step == nil {
		return out
	}
	for _, item := range step.DeclaredRules {
		if hasSelf(item.Sources) {
			add(item.Rule, "self")
		}
	}
	for _, lc := range step.Lifecycles {
		if a := m.Actions[lc]; a != nil {
			for rule := range a.Rules {
				add(rule, lc)
			}
		}
	}
	if step.Kind == "service" {
		for rule := range m.serviceRules[step.Service] {
			for producer := range m.stepRuleProducers[step.Service][rule] {
				add(rule, producer)
			}
		}
	}
	return out
}

// ExpectedErrors 返回 step 必须携带的错误及可能来源。
func (m *Model) ExpectedErrors(serviceID, stepID string) map[string]map[string]bool {
	step := m.step(serviceID, stepID)
	out := map[string]map[string]bool{}
	add := func(code, source string) {
		if code == "" || source == "" {
			return
		}
		if out[code] == nil {
			out[code] = map[string]bool{}
		}
		out[code][source] = true
	}
	if step == nil {
		return out
	}
	for _, item := range step.DeclaredErrors {
		if hasSelf(item.Sources) {
			add(item.Error, "self")
		}
	}
	for code := range m.QueryErrors[step.Query] {
		add(code, step.Query)
	}
	for code := range m.ProtocolErrors[step.Protocol] {
		add(code, step.Protocol)
	}
	for code := range m.QueueErrors[step.Queue] {
		add(code, step.Queue)
	}
	for code := range m.CronErrors[step.Cron] {
		add(code, step.Cron)
	}
	if step.Kind == "service" {
		for code := range m.serviceErrors[step.Service] {
			for producer := range m.stepErrorProducers[step.Service][code] {
				add(code, producer)
			}
		}
	}
	for _, lc := range step.Lifecycles {
		if a := m.Actions[lc]; a != nil {
			for code := range a.Errors {
				add(code, lc)
			}
		}
	}
	for _, vid := range step.Validations {
		if code := m.Validations[vid]; code != "" {
			add(code, vid)
		}
	}
	return out
}

// MergedRules 返回写回文件的完整规则列表：手写项保持原顺序，派生项按 ID 排序。
func (m *Model) MergedRules(serviceID, stepID string) []RuleRef {
	step := m.step(serviceID, stepID)
	if step == nil {
		return nil
	}
	expected := m.ExpectedRules(serviceID, stepID)
	out := []RuleRef{}
	seen := map[string]bool{}
	for _, item := range step.DeclaredRules {
		if item.Rule == "" || seen[item.Rule] {
			continue
		}
		sources := expected[item.Rule]
		if len(sources) == 0 && len(item.Sources) > 0 {
			continue
		}
		out = append(out, RuleRef{Rule: item.Rule, Sources: mergeSources(item.Sources, sources)})
		seen[item.Rule] = true
	}
	for _, rule := range sortedKeys(expected) {
		if !seen[rule] {
			out = append(out, RuleRef{Rule: rule, Sources: sortedSources(expected[rule])})
			seen[rule] = true
		}
	}
	return out
}

// MergedErrors 返回写回文件的完整错误列表。
func (m *Model) MergedErrors(serviceID, stepID string) []ErrorRef {
	step := m.step(serviceID, stepID)
	if step == nil {
		return nil
	}
	expected := m.ExpectedErrors(serviceID, stepID)
	out := []ErrorRef{}
	seen := map[string]bool{}
	for _, item := range step.DeclaredErrors {
		if item.Error == "" || seen[item.Error] {
			continue
		}
		sources := expected[item.Error]
		if len(sources) == 0 && len(item.Sources) > 0 {
			continue
		}
		out = append(out, ErrorRef{Error: item.Error, Sources: mergeSources(item.Sources, sources)})
		seen[item.Error] = true
	}
	for _, code := range sortedKeys(expected) {
		if !seen[code] {
			out = append(out, ErrorRef{Error: code, Sources: sortedSources(expected[code])})
			seen[code] = true
		}
	}
	return out
}

func (m *Model) step(serviceID, stepID string) *Step {
	svc := m.Services[serviceID]
	if svc == nil {
		return nil
	}
	for i := range svc.Steps {
		if svc.Steps[i].ID == stepID {
			return &svc.Steps[i]
		}
	}
	return nil
}

func loadYAML(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return doc, nil
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func stringList(v any) []string {
	var out []string
	for _, item := range asList(v) {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func stringSet(values []any) map[string]bool {
	out := map[string]bool{}
	for _, item := range values {
		if s, ok := item.(string); ok && s != "" {
			out[s] = true
		}
	}
	return out
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func sortedKeys(m map[string]map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sourceList(v any) []string {
	switch value := v.(type) {
	case string:
		if value == "" {
			return nil
		}
		return []string{value}
	case []any:
		var out []string
		for _, item := range value {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func hasSelf(sources []string) bool {
	if len(sources) == 0 {
		return true
	}
	for _, source := range sources {
		if source == "" || source == "self" {
			return true
		}
	}
	return false
}

// mergeSources 合并手写来源与闭包期望来源：丢弃 stale 来源，补齐全部期望来源。
func mergeSources(declared []string, expected map[string]bool) []string {
	if len(expected) == 0 {
		if len(declared) == 0 {
			return []string{"self"}
		}
		return sortedSources(map[string]bool{"self": true})
	}
	set := map[string]bool{}
	for _, source := range declared {
		if expected[source] {
			set[source] = true
		}
	}
	for source := range expected {
		set[source] = true
	}
	return sortedSources(set)
}

func sortedSources(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for source := range set {
		out = append(out, source)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i] == "self" {
			return out[j] != "self"
		}
		if out[j] == "self" {
			return false
		}
		return out[i] < out[j]
	})
	return out
}
