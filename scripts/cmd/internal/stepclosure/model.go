// Package stepclosure 计算 service step 的规则/错误闭包。
// checker 用它校验，gen-graph 用它写回派生条目，避免两套推导逻辑漂移。
package stepclosure

import (
	"fmt"
	"os"
	"sort"

	"gopkg.in/yaml.v3"
)

// Sources 是各契约类型的文件列表；由调用方按 _meta targets 解析后传入。
type Sources struct {
	Services   []string
	Queries    []string
	Entities   []string
	Lifecycles []string
	Events     []string
}

// Model 是规则/错误闭包所需的契约事实。
type Model struct {
	Services     map[string]*Service
	QueryErrors  map[string]map[string]bool
	Validations  map[string]string
	EventErrors  map[string]map[string]bool // 同步事件错误：topic.publish / dispatch
	Actions      map[string]*Action
	Gates        map[string]*Gate
	Lifecycles   map[string]map[string]bool
	ActionStates map[string]map[string]bool

	serviceErrors map[string]map[string]bool
	serviceRules  map[string]map[string]bool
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
	Lifecycles     []LifecycleRef
	Validations    []string
	Events         []string
	DeclaredRules  []RuleRef
	DeclaredErrors []ErrorRef
}

type LifecycleRef struct {
	Ref  string
	Kind string
}

type RuleRef struct {
	Rule   string
	Source string
}

type ErrorRef struct {
	Error  string
	Source string
}

type Action struct {
	Kind      string
	Lifecycle string
	States    map[string]bool
	Rules     map[string]bool
	Errors    map[string]bool
}

type Gate struct {
	Lifecycle string
	Values    map[string]bool
}

// Load 解析文件并计算所有 service 的规则/错误闭包。
func Load(s Sources) (*Model, error) {
	m := &Model{
		Services:      map[string]*Service{},
		QueryErrors:   map[string]map[string]bool{},
		Validations:   map[string]string{},
		EventErrors:   map[string]map[string]bool{},
		Actions:       map[string]*Action{},
		Gates:         map[string]*Gate{},
		Lifecycles:    map[string]map[string]bool{},
		ActionStates:  map[string]map[string]bool{},
		serviceErrors: map[string]map[string]bool{},
		serviceRules:  map[string]map[string]bool{},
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
			m.QueryErrors[fileID+".queries."+id] = stringSet(asList(q["errors"]))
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
	for _, file := range s.Events {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["topics"]) {
			t, _ := asMap(raw)
			id, _ := t["id"].(string)
			if id == "" {
				continue
			}
			publish, _ := asMap(t["publish"])
			m.EventErrors[fileID+".topics."+id] = stringSet(asList(publish["errors"]))
		}
		for _, raw := range asList(doc["dispatches"]) {
			d, _ := asMap(raw)
			id, _ := d["id"].(string)
			if id == "" {
				continue
			}
			m.EventErrors[fileID+".dispatches."+id] = stringSet(asList(d["errors"]))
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
			a := &Action{Kind: kind, Lifecycle: fileID, States: statesSet, Rules: map[string]bool{}, Errors: map[string]bool{}}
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
			m.Gates[fileID+".gates."+id] = &Gate{Lifecycle: fileID, Values: stringSet(asList(g["values"]))}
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
				step := Step{
					ID:          stringValue(st["id"]),
					Kind:        stringValue(st["kind"]),
					Query:       stringValue(st["query"]),
					Service:     stringValue(st["service"]),
					Validations: stringList(st["validations"]),
				}
				for _, rawLc := range asList(st["lifecycles"]) {
					if lc, ok := asMap(rawLc); ok {
						step.Lifecycles = append(step.Lifecycles, LifecycleRef{Ref: stringValue(lc["ref"]), Kind: stringValue(lc["kind"])})
					}
				}
				for _, rawEvent := range asList(st["events"]) {
					if ev, ok := asMap(rawEvent); ok {
						if ref := stringValue(ev["ref"]); ref != "" {
							step.Events = append(step.Events, ref)
						}
					}
				}
				for _, rawRule := range asList(st["rules"]) {
					if rule, ok := asMap(rawRule); ok {
						step.DeclaredRules = append(step.DeclaredRules, RuleRef{Rule: stringValue(rule["rule"]), Source: stringValue(rule["source"])})
					} else if rule, ok := rawRule.(string); ok && rule != "" {
						step.DeclaredRules = append(step.DeclaredRules, RuleRef{Rule: rule})
					}
				}
				for _, rawErr := range asList(st["errors"]) {
					if err, ok := asMap(rawErr); ok {
						step.DeclaredErrors = append(step.DeclaredErrors, ErrorRef{Error: stringValue(err["error"]), Source: stringValue(err["source"])})
					} else if code, ok := rawErr.(string); ok && code != "" {
						step.DeclaredErrors = append(step.DeclaredErrors, ErrorRef{Error: code})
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
	var errWalk func(string, map[string]bool) map[string]bool
	errWalk = func(id string, stack map[string]bool) map[string]bool {
		if cached, ok := m.serviceErrors[id]; ok {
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
				for _, item := range step.DeclaredErrors {
					if item.Source == "" {
						out[item.Error] = true
					}
				}
				for code := range m.QueryErrors[step.Query] {
					out[code] = true
				}
				if step.Kind == "service" {
					for code := range errWalk(step.Service, stack) {
						out[code] = true
					}
				}
				for _, lc := range step.Lifecycles {
					if a := m.Actions[lc.Ref]; a != nil {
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
				for _, ref := range step.Events {
					for code := range m.EventErrors[ref] {
						out[code] = true
					}
				}
			}
		}
		delete(stack, id)
		m.serviceErrors[id] = out
		return out
	}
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
					if item.Source == "" {
						out[item.Rule] = true
					}
				}
				for _, lc := range step.Lifecycles {
					if a := m.Actions[lc.Ref]; a != nil {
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
		errWalk(id, map[string]bool{})
		ruleWalk(id, map[string]bool{})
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

// ActionErrors 返回动作 ID -> requires on_violation 错误。
func (m *Model) ActionErrors() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for id, action := range m.Actions {
		out[id] = action.Errors
	}
	return out
}

// GateValues 返回 gate ID -> 允许状态集合。
func (m *Model) GateValues() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for id, gate := range m.Gates {
		out[id] = gate.Values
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

// ServiceRules 返回 service 的完整规则集。
func (m *Model) ServiceRules() map[string]map[string]bool { return m.serviceRules }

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
	for _, lc := range step.Lifecycles {
		if a := m.Actions[lc.Ref]; a != nil {
			for rule := range a.Rules {
				add(rule, lc.Ref)
			}
		}
	}
	if step.Kind == "service" {
		for rule := range m.serviceRules[step.Service] {
			add(rule, step.Service)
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
	for code := range m.QueryErrors[step.Query] {
		add(code, step.Query)
	}
	if step.Kind == "service" {
		for code := range m.serviceErrors[step.Service] {
			add(code, step.Service)
		}
	}
	for _, lc := range step.Lifecycles {
		if a := m.Actions[lc.Ref]; a != nil {
			for code := range a.Errors {
				add(code, lc.Ref)
			}
		}
	}
	for _, vid := range step.Validations {
		if code := m.Validations[vid]; code != "" {
			add(code, vid)
		}
	}
	for _, ref := range step.Events {
		for code := range m.EventErrors[ref] {
			add(code, ref)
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
		if len(sources) == 0 && item.Source != "" {
			continue
		}
		source := item.Source
		if len(sources) > 0 && !sources[source] {
			source = firstKey(sources)
		}
		out = append(out, RuleRef{Rule: item.Rule, Source: source})
		seen[item.Rule] = true
	}
	for _, rule := range sortedKeys(expected) {
		if !seen[rule] {
			out = append(out, RuleRef{Rule: rule, Source: firstKey(expected[rule])})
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
		if len(sources) == 0 && item.Source != "" {
			continue
		}
		source := item.Source
		if len(sources) > 0 && !sources[source] {
			source = firstKey(sources)
		}
		out = append(out, ErrorRef{Error: item.Error, Source: source})
		seen[item.Error] = true
	}
	for _, code := range sortedKeys(expected) {
		if !seen[code] {
			out = append(out, ErrorRef{Error: code, Source: firstKey(expected[code])})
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

func firstKey(m map[string]bool) string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return ""
	}
	return out[0]
}
