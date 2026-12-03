// anchors.go 从 service steps 反向生成 rules/lifecycles/events 的实现锚点。
//
// 生成物：feature.flows.rules[].implemented_by、cap.lifecycles 的 create.services/destroy.services/
// transitions[].implemented_by、cap.events.topics[].emitted_by / consumers。
// checker 负责结构，gen-graph 负责一致性。
package graph

import (
	"fmt"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// operationRuleAnchor 是 flow operation 规则的一个 generated 锚点。
type operationRuleAnchor struct {
	Operation     string
	Step          string
	Rule          string
	ImplementedBy []string
}

// lifecycleFileAction 是生命周期文件里的一个动作，供 Write/Check 定位。
type lifecycleFileAction struct {
	id   string
	name string
	kind string // create / destroy / transition
}

// Anchors 保存 service step 对 rules / lifecycles / events 的反向索引。
type Anchors struct {
	Rules          map[string][]string
	LifecycleSteps map[string][]string
	Events         map[string][]string
	ServiceUsedBy  map[string][]string

	FlowRuleUsedBy      map[string][]string
	FlowOperationUsedBy map[string][]string
	ErrorUsedBy         map[string][]string

	RuleFiles           map[string][]string
	OperationFiles      map[string][]string
	OperationRuleFiles  map[string][]operationRuleAnchor
	LifecycleFiles      map[string][]lifecycleFileAction
	LifecycleStates     map[string][]string
	LifecycleStateSteps map[string]map[string][]string
	EventFiles          map[string][]string
	DispatchFiles       map[string][]string
	ErrorFiles          map[string][]string
}

func newAnchors() *Anchors {
	return &Anchors{
		Rules:               map[string][]string{},
		LifecycleSteps:      map[string][]string{},
		Events:              map[string][]string{},
		ServiceUsedBy:       map[string][]string{},
		FlowRuleUsedBy:      map[string][]string{},
		FlowOperationUsedBy: map[string][]string{},
		ErrorUsedBy:         map[string][]string{},
		RuleFiles:           map[string][]string{},
		OperationFiles:      map[string][]string{},
		OperationRuleFiles:  map[string][]operationRuleAnchor{},
		LifecycleFiles:      map[string][]lifecycleFileAction{},
		LifecycleStates:     map[string][]string{},
		LifecycleStateSteps: map[string]map[string][]string{},
		EventFiles:          map[string][]string{},
		DispatchFiles:       map[string][]string{},
		ErrorFiles:          map[string][]string{},
	}
}

func (a *Anchors) addRule(ruleID, serviceID string) {
	if ruleID == "" || contains(a.Rules[ruleID], serviceID) {
		return
	}
	a.Rules[ruleID] = append(a.Rules[ruleID], serviceID)
}

func (a *Anchors) addLifecycleStep(actionID, stepID string) {
	if actionID == "" || stepID == "" {
		return
	}
	if !contains(a.LifecycleSteps[actionID], stepID) {
		a.LifecycleSteps[actionID] = append(a.LifecycleSteps[actionID], stepID)
	}
}

func (a *Anchors) addEvent(eventID, serviceID string) {
	if eventID == "" || contains(a.Events[eventID], serviceID) {
		return
	}
	a.Events[eventID] = append(a.Events[eventID], serviceID)
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

// computeAnchors 扫描 services 的 steps，并登记 rules/states/events 的文件归属。
func computeAnchors(root string, serviceTarget scanTarget) (*Anchors, error) {
	a := newAnchors()
	stepStates := map[string]map[string][]string{}
	serviceCalls := map[string][]string{}
	httpService := map[string]string{}
	httpPageUsedBy := map[string][]string{}
	for _, f := range glob(root, filepath.Join(serviceTarget.dir, serviceTarget.glob)) {
		doc, err := loadYAML(f)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		if fileID == "" {
			continue
		}
		for _, raw := range asList(doc["services"]) {
			item, _ := asMap(raw)
			name, _ := item["id"].(string)
			if name == "" {
				continue
			}
			serviceID := contractid.ServiceID(fileID, name)
			for _, rawStep := range asList(item["steps"]) {
				step, _ := asMap(rawStep)
				stepID, _ := step["id"].(string)
				fullStepID := contractid.PathID(serviceID, "steps", stepID)
				if ref, _ := step["service"].(string); ref != "" {
					serviceCalls[serviceID] = append(serviceCalls[serviceID], ref)
				}
				if stepID != "" {
					if parsed := parseStateGate(step["state_gate"]); len(parsed) > 0 {
						stepStates[fullStepID] = parsed
					}
				}
				for _, rawL := range asList(step["lifecycles"]) {
					actionID, _ := rawL.(string)
					a.addLifecycleStep(actionID, fullStepID)
				}
				switch kind, _ := step["kind"].(string); kind {
				case "logic", "when":
					for _, rawRule := range asList(step["rules"]) {
						rm, _ := rawRule.(map[string]any)
						ruleID, _ := rm["rule"].(string)
						if ruleID != "" {
							a.addRule(ruleID, serviceID)
						}
					}
				case "events":
					for _, rawEvent := range asList(step["events"]) {
						ev, _ := asMap(rawEvent)
						eventID, _ := ev["ref"].(string)
						if eventID != "" {
							a.addEvent(eventID, serviceID)
						}
					}
				case "service":
					if ref, _ := step["service"].(string); ref != "" {
						a.ServiceUsedBy[ref] = append(a.ServiceUsedBy[ref], serviceID)
					}
				}
			}
		}
	}
	if protocolTarget, err := resolveTarget(root, "cap.protocols.http"); err == nil {
		for _, f := range glob(root, filepath.Join(protocolTarget.dir, protocolTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			contractid.NormalizeHTTPDoc(doc)
			paths, _ := asMap(doc["paths"])
			for _, rawOps := range paths {
				ops, _ := asMap(rawOps)
				for _, rawOp := range ops {
					op, _ := asMap(rawOp)
					svc, _ := op["service"].(string)
					cid, _ := op["id"].(string)
					if contract, ok := asMap(op["contract"]); ok {
						svc, _ = contract["service"].(string)
						cid, _ = contract["id"].(string)
					}
					if svc != "" && cid != "" {
						a.ServiceUsedBy[svc] = append(a.ServiceUsedBy[svc], cid)
						httpService[cid] = svc
						httpPageUsedBy[cid] = stringList(op["used_by"])
					}
				}
			}
		}
	}
	if eventTarget, err := resolveTarget(root, "cap.events"); err == nil {
		for _, f := range glob(root, filepath.Join(eventTarget.dir, eventTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			contractid.NormalizeEventDoc(doc)
			for _, raw := range asList(doc["topics"]) {
				topic, _ := asMap(raw)
				for _, rawSub := range asList(topic["subscribe"]) {
					sub, _ := asMap(rawSub)
					svc, _ := sub["service"].(string)
					id, _ := sub["id"].(string)
					if svc != "" && id != "" {
						a.ServiceUsedBy[svc] = append(a.ServiceUsedBy[svc], id)
					}
				}
			}
			for _, key := range []string{"crons", "dispatches"} {
				for _, raw := range asList(doc[key]) {
					item, _ := asMap(raw)
					svc, _ := item["service"].(string)
					id, _ := item["id"].(string)
					if svc != "" && id != "" {
						a.ServiceUsedBy[svc] = append(a.ServiceUsedBy[svc], id)
					}
				}
			}
		}
	}
	for id := range a.Rules {
		a.Rules[id] = uniqueSorted(a.Rules[id])
	}
	for id := range a.LifecycleSteps {
		a.LifecycleSteps[id] = uniqueSorted(a.LifecycleSteps[id])
	}
	for id := range a.Events {
		a.Events[id] = uniqueSorted(a.Events[id])
	}
	for id := range a.ServiceUsedBy {
		a.ServiceUsedBy[id] = uniqueSorted(a.ServiceUsedBy[id])
	}

	// 登记文件归属，供 Write 定位。
	ruleTarget, err := resolveTarget(root, "feature.flows")
	if err == nil {
		for _, f := range glob(root, filepath.Join(ruleTarget.dir, ruleTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			relFile := rel(root, f)
			flowID, _ := doc["id"].(string)
			for _, raw := range asList(doc["rules"]) {
				item, _ := asMap(raw)
				id, _ := item["id"].(string)
				if id != "" {
					a.RuleFiles[relFile] = append(a.RuleFiles[relFile], id)
				}
			}
			for _, raw := range asList(doc["operations"]) {
				operation, _ := asMap(raw)
				operationID, _ := operation["id"].(string)
				if operationID == "" {
					continue
				}
				fullOperationID := flowID + ".operations." + operationID
				a.OperationFiles[relFile] = append(a.OperationFiles[relFile], operationID)
				roots := map[string]bool{}
				for _, rawStep := range asList(operation["steps"]) {
					step, _ := asMap(rawStep)
					for _, opID := range stringList(step["protocols"]) {
						if svc := httpService[opID]; svc != "" {
							roots[svc] = true
						}
						a.FlowOperationUsedBy[fullOperationID] = append(a.FlowOperationUsedBy[fullOperationID], httpPageUsedBy[opID]...)
					}
				}
				closure := map[string]bool{}
				var visit func(string)
				visit = func(service string) {
					if service == "" || closure[service] {
						return
					}
					closure[service] = true
					for _, callee := range serviceCalls[service] {
						visit(callee)
					}
				}
				for svc := range roots {
					visit(svc)
				}
				for _, rawStep := range asList(operation["steps"]) {
					step, _ := asMap(rawStep)
					stepID, _ := step["id"].(string)
					kind, _ := step["kind"].(string)
					for _, rawRule := range asList(step["rules"]) {
						item, _ := asMap(rawRule)
						ruleID, _ := item["rule"].(string)
						if ruleID == "" {
							continue
						}
						a.FlowRuleUsedBy[ruleID] = append(a.FlowRuleUsedBy[ruleID], fullOperationID)
						if kind == "frontend" {
							continue
						}
						var implemented []string
						for _, svc := range a.Rules[ruleID] {
							if closure[svc] {
								implemented = append(implemented, svc)
							}
						}
						a.OperationRuleFiles[relFile] = append(a.OperationRuleFiles[relFile], operationRuleAnchor{
							Operation:     operationID,
							Step:          stepID,
							Rule:          ruleID,
							ImplementedBy: uniqueSorted(implemented),
						})
					}
					for _, rawErr := range asList(step["errors"]) {
						code := ""
						if m, ok := asMap(rawErr); ok {
							code, _ = m["error"].(string)
						} else if v, ok := rawErr.(string); ok {
							code = v
						}
						if code == "" {
							continue
						}
						stepFullID := fullOperationID + ".steps." + stepID
						a.ErrorUsedBy[code] = append(a.ErrorUsedBy[code], stepFullID)
					}
				}
			}
		}
	}
	if errorTarget, err := resolveTarget(root, "platform.errors"); err == nil {
		for _, f := range glob(root, filepath.Join(errorTarget.dir, errorTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			fileID, _ := doc["id"].(string)
			relFile := rel(root, f)
			for _, raw := range asList(doc["errors"]) {
				item, _ := asMap(raw)
				id, _ := item["id"].(string)
				if id != "" {
					a.ErrorFiles[relFile] = append(a.ErrorFiles[relFile], contractid.ErrorID(fileID, id))
				}
			}
		}
	}
	eventTarget, err := resolveTarget(root, "cap.events")
	if err == nil {
		for _, f := range glob(root, filepath.Join(eventTarget.dir, eventTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			relFile := rel(root, f)
			for _, raw := range asList(doc["topics"]) {
				item, _ := asMap(raw)
				id, _ := item["id"].(string)
				if id != "" {
					a.EventFiles[relFile] = append(a.EventFiles[relFile], id)
				}
			}
			for _, raw := range asList(doc["dispatches"]) {
				item, _ := asMap(raw)
				id, _ := item["id"].(string)
				if id != "" {
					a.DispatchFiles[relFile] = append(a.DispatchFiles[relFile], id)
				}
			}
		}
	}
	lifecycleTarget, err := resolveTarget(root, "cap.lifecycles")
	if err == nil {
		for _, f := range glob(root, filepath.Join(lifecycleTarget.dir, lifecycleTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			fileID, _ := doc["id"].(string)
			relFile := rel(root, f)
			if _, ok := asMap(doc["create"]); ok {
				actionID := fileID + ".create"
				a.LifecycleFiles[relFile] = append(a.LifecycleFiles[relFile], lifecycleFileAction{id: actionID, name: "create", kind: "create"})
			}
			if _, ok := asMap(doc["destroy"]); ok {
				actionID := fileID + ".destroy"
				a.LifecycleFiles[relFile] = append(a.LifecycleFiles[relFile], lifecycleFileAction{id: actionID, name: "destroy", kind: "destroy"})
			}
			for _, raw := range asList(doc["transitions"]) {
				item, _ := asMap(raw)
				name, _ := item["id"].(string)
				if name == "" {
					continue
				}
				actionID := fileID + ".transitions." + name
				a.LifecycleFiles[relFile] = append(a.LifecycleFiles[relFile], lifecycleFileAction{id: actionID, name: name, kind: "transition"})
			}
			statesObj, _ := asMap(doc["states"])
			order := lifecycleStateNames(statesObj["values"])
			a.LifecycleStates[fileID] = order
			stepsByState := map[string][]string{}
			for stepID, byLifecycle := range stepStates {
				values, ok := byLifecycle[fileID]
				if !ok {
					continue
				}
				for _, state := range values {
					stepsByState[state] = append(stepsByState[state], stepID)
				}
			}
			for state := range stepsByState {
				stepsByState[state] = uniqueSorted(stepsByState[state])
			}
			a.LifecycleStateSteps[fileID] = stepsByState
		}
	}
	for id := range a.FlowRuleUsedBy {
		a.FlowRuleUsedBy[id] = uniqueSorted(a.FlowRuleUsedBy[id])
	}
	for id := range a.FlowOperationUsedBy {
		a.FlowOperationUsedBy[id] = uniqueSorted(a.FlowOperationUsedBy[id])
	}
	for id := range a.ErrorUsedBy {
		a.ErrorUsedBy[id] = uniqueSorted(a.ErrorUsedBy[id])
	}
	return a, nil
}

func lifecycleStateNames(raw any) []string {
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

// parseStateGate 读取 step.state_gate 的 lifecycle -> values；省略表示全部允许。
func parseStateGate(raw any) map[string][]string {
	out := map[string][]string{}
	for _, item := range asList(raw) {
		m, _ := asMap(item)
		lifecycleID, _ := m["lifecycle"].(string)
		if lifecycleID == "" {
			continue
		}
		out[lifecycleID] = stringList(m["values"])
	}
	return out
}

func uniqueSorted(values []string) []string {
	set := map[string]bool{}
	for _, v := range values {
		if v != "" {
			set[v] = true
		}
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// Write 把锚点写回 rules/states/events 文件。
func (a *Anchors) Write(root string) ([]string, error) {
	var changed []string
	for _, file := range sortedStringKeys(a.RuleFiles) {
		stem := strings.TrimSuffix(filepath.Base(file), ".yaml")
		for _, id := range a.RuleFiles[file] {
			full := contractid.FlowRuleID(stem, id)
			ok, err := syncItemField(filepath.Join(root, file), "rules", "id", id, "used_by", a.FlowRuleUsedBy[full])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedStringKeys(a.OperationFiles) {
		for _, id := range a.OperationFiles[file] {
			doc, err := loadYAML(filepath.Join(root, file))
			if err != nil {
				return changed, err
			}
			flowID, _ := doc["id"].(string)
			full := flowID + ".operations." + id
			ok, err := syncItemField(filepath.Join(root, file), "operations", "id", id, "used_by", a.FlowOperationUsedBy[full])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedStringKeys(a.ErrorFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return changed, err
		}
		fileID, _ := doc["id"].(string)
		for _, full := range a.ErrorFiles[file] {
			id := strings.TrimPrefix(full, fileID+".errors.")
			ok, err := syncItemFieldBlock(filepath.Join(root, file), "errors", "id", id, "used_by", a.ErrorUsedBy[full])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedOperationRuleKeys(a.OperationRuleFiles) {
		for _, anchor := range a.OperationRuleFiles[file] {
			ok, err := syncStepRuleField(filepath.Join(root, file), anchor.Operation, anchor.Step, anchor.Rule, anchor.ImplementedBy)
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedLifecycleFileKeys(a.LifecycleFiles) {
		for _, item := range a.LifecycleFiles[file] {
			if item.kind == "transition" {
				ok, err := syncItemFieldBlock(filepath.Join(root, file), "transitions", "id", item.name, "implemented_by", a.LifecycleSteps[item.id])
				if err != nil {
					return changed, err
				}
				if ok {
					changed = append(changed, file)
				}
				continue
			}
			ok, err := syncNestedField(filepath.Join(root, file), item.kind, "implemented_by", a.LifecycleSteps[item.id])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedLifecycleFileKeys(a.LifecycleFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return changed, err
		}
		fileID, _ := doc["id"].(string)
		ok, err := syncLifecycleStateFile(filepath.Join(root, file), a.LifecycleStates[fileID], a.LifecycleStateSteps[fileID])
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	for _, file := range sortedStringKeys(a.EventFiles) {
		fileID := contractid.PrefixID("cap.events.", strings.TrimSuffix(filepath.Base(file), ".yaml"))
		for _, id := range a.EventFiles[file] {
			full := contractid.EventTopicID(fileID, id)
			ok, err := syncItemNestedField(filepath.Join(root, file), "topics", "id", id, "publish", "emitted_by", a.Events[full])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedStringKeys(a.DispatchFiles) {
		fileID := contractid.PrefixID("cap.events.", strings.TrimSuffix(filepath.Base(file), ".yaml"))
		for _, id := range a.DispatchFiles[file] {
			full := contractid.EventDispatchID(fileID, id)
			ok, err := syncItemField(filepath.Join(root, file), "dispatches", "id", id, "emitted_by", a.Events[full])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	if serviceTarget, err := resolveTarget(root, "cap.services"); err == nil {
		for _, f := range glob(root, filepath.Join(serviceTarget.dir, serviceTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return changed, err
			}
			fileID, _ := doc["id"].(string)
			relFile := rel(root, f)
			for _, raw := range asList(doc["services"]) {
				item, _ := asMap(raw)
				name, _ := item["id"].(string)
				if name == "" {
					continue
				}
				ok, err := syncItemFieldBlock(filepath.Join(root, relFile), "services", "id", name, "used_by", a.ServiceUsedBy[contractid.ServiceID(fileID, name)])
				if err != nil {
					return changed, err
				}
				if ok {
					changed = append(changed, relFile)
				}
			}
		}
	}
	return changed, nil
}

// Check 返回锚点漂移；不写文件。
func (a *Anchors) Check(root string) ([]string, error) {
	var drift []string
	for _, file := range sortedStringKeys(a.RuleFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		stem := strings.TrimSuffix(filepath.Base(file), ".yaml")
		for _, raw := range asList(doc["rules"]) {
			item, _ := asMap(raw)
			name, _ := item["id"].(string)
			if name == "" {
				continue
			}
			full := contractid.FlowRuleID(stem, name)
			got := stringList(item["used_by"])
			if !sameSet(got, a.FlowRuleUsedBy[full]) {
				drift = append(drift, fmt.Sprintf("%s: %s.used_by must be %v, got %v", file, name, a.FlowRuleUsedBy[full], got))
			}
		}
	}
	for _, file := range sortedStringKeys(a.OperationFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		flowID, _ := doc["id"].(string)
		for _, raw := range asList(doc["operations"]) {
			operation, _ := asMap(raw)
			id, _ := operation["id"].(string)
			if id == "" {
				continue
			}
			full := flowID + ".operations." + id
			got := stringList(operation["used_by"])
			if !sameSet(got, a.FlowOperationUsedBy[full]) {
				drift = append(drift, fmt.Sprintf("%s: %s.used_by must be %v, got %v", file, id, a.FlowOperationUsedBy[full], got))
			}
		}
	}
	for _, file := range sortedStringKeys(a.ErrorFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["errors"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			full := contractid.ErrorID(fileID, id)
			got := stringList(item["used_by"])
			if !sameSet(got, a.ErrorUsedBy[full]) {
				drift = append(drift, fmt.Sprintf("%s: %s.used_by must be %v, got %v", file, id, a.ErrorUsedBy[full], got))
			}
		}
	}
	for _, file := range sortedOperationRuleKeys(a.OperationRuleFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		operations := map[string]map[string]any{}
		for _, raw := range asList(doc["operations"]) {
			operation, _ := asMap(raw)
			if id, _ := operation["id"].(string); id != "" {
				operations[id] = operation
			}
		}
		for _, anchor := range a.OperationRuleFiles[file] {
			operation := operations[anchor.Operation]
			if operation == nil {
				drift = append(drift, fmt.Sprintf("%s: operation %s not found", file, anchor.Operation))
				continue
			}
			var step map[string]any
			for _, rawStep := range asList(operation["steps"]) {
				candidate, _ := asMap(rawStep)
				if id, _ := candidate["id"].(string); id == anchor.Step {
					step = candidate
					break
				}
			}
			if step == nil {
				drift = append(drift, fmt.Sprintf("%s: operation %s step %s not found", file, anchor.Operation, anchor.Step))
				continue
			}
			for _, rawRule := range asList(step["rules"]) {
				item, _ := asMap(rawRule)
				if ruleID, _ := item["rule"].(string); ruleID != anchor.Rule {
					continue
				}
				got := stringList(item["implemented_by"])
				if !sameSet(got, anchor.ImplementedBy) {
					drift = append(drift, fmt.Sprintf("%s: %s.steps.%s.rules.%s.implemented_by must be %v, got %v", file, anchor.Operation, anchor.Step, anchor.Rule, anchor.ImplementedBy, got))
				}
			}
		}
	}
	for _, file := range sortedLifecycleFileKeys(a.LifecycleFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, item := range a.LifecycleFiles[file] {
			if item.kind == "transition" {
				for _, raw := range asList(doc["transitions"]) {
					tr, _ := asMap(raw)
					name, _ := tr["id"].(string)
					if fileID+".transitions."+name != item.id {
						continue
					}
					got := stringList(tr["implemented_by"])
					if !sameSet(got, a.LifecycleSteps[item.id]) {
						drift = append(drift, fmt.Sprintf("%s: %s.implemented_by must be %v, got %v", file, item.id, a.LifecycleSteps[item.id], got))
					}
				}
				continue
			}
			obj, _ := asMap(doc[item.kind])
			got := []string{}
			if obj != nil {
				got = stringList(obj["implemented_by"])
			}
			want := a.LifecycleSteps[item.id]
			if !sameSet(got, want) {
				drift = append(drift, fmt.Sprintf("%s: %s.implemented_by must be %v, got %v", file, item.id, want, got))
			}
		}
		states, _ := asMap(doc["states"])
		if gotOrder := lifecycleStateNames(states["values"]); !sameStringOrder(gotOrder, a.LifecycleStates[fileID]) {
			drift = append(drift, fmt.Sprintf("%s: states.values order must be %v, got %v", file, a.LifecycleStates[fileID], gotOrder))
		}
		if !sameLifecycleSteps(states["values"], a.LifecycleStateSteps[fileID]) {
			drift = append(drift, fmt.Sprintf("%s: states.values[].steps is out of date", file))
		}
	}
	for _, file := range sortedStringKeys(a.EventFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		fileID := contractid.PrefixID("cap.events.", strings.TrimSuffix(filepath.Base(file), ".yaml"))
		for _, raw := range asList(doc["topics"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			publish, _ := asMap(item["publish"])
			got := []string{}
			if publish != nil {
				got = stringList(publish["emitted_by"])
			}
			full := contractid.EventTopicID(fileID, id)
			if !sameSet(got, a.Events[full]) {
				drift = append(drift, fmt.Sprintf("%s: %s.publish.emitted_by must be %v, got %v", file, id, a.Events[full], got))
			}
		}
	}
	for _, file := range sortedStringKeys(a.DispatchFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		fileID := contractid.PrefixID("cap.events.", strings.TrimSuffix(filepath.Base(file), ".yaml"))
		for _, raw := range asList(doc["dispatches"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			got := stringList(item["emitted_by"])
			full := contractid.EventDispatchID(fileID, id)
			if !sameSet(got, a.Events[full]) {
				drift = append(drift, fmt.Sprintf("%s: %s.emitted_by must be %v, got %v", file, id, a.Events[full], got))
			}
		}
	}
	if serviceTarget, err := resolveTarget(root, "cap.services"); err == nil {
		for _, f := range glob(root, filepath.Join(serviceTarget.dir, serviceTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			fileID, _ := doc["id"].(string)
			relFile := rel(root, f)
			for _, raw := range asList(doc["services"]) {
				item, _ := asMap(raw)
				name, _ := item["id"].(string)
				if name == "" {
					continue
				}
				got := stringList(item["used_by"])
				want := a.ServiceUsedBy[contractid.ServiceID(fileID, name)]
				if !sameSet(got, want) {
					drift = append(drift, fmt.Sprintf("%s: %s.used_by must be %v, got %v", relFile, fileID+"."+name, want, got))
				}
			}
		}
	}
	return drift, nil
}

// sortedOperationRuleKeys 返回 operation rule 锚点的文件键。
func sortedOperationRuleKeys(m map[string][]operationRuleAnchor) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedStringKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedLifecycleFileKeys(m map[string][]lifecycleFileAction) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// syncLifecycleStateFile 重写 states.values 为 [{value, steps}]，保持状态顺序。
func syncLifecycleStateFile(path string, order []string, steps map[string][]string) (bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	doc := map[string]any{}
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	states, _ := asMap(doc["states"])
	gotOrder := lifecycleStateNames(states["values"])
	if sameStringOrder(gotOrder, order) && sameLifecycleSteps(states["values"], steps) {
		return false, nil
	}
	items := make([]string, 0, len(order))
	for _, state := range order {
		items = append(items, fmt.Sprintf("{ value: %s, steps: %s }", state, renderFlowList(steps[state])))
	}
	out, err := applyNestedList(src, "states", "initial", "values", items)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, writeAtomic(path, out)
}

func sameStringOrder(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameLifecycleSteps(raw any, want map[string][]string) bool {
	for _, item := range asList(raw) {
		m, ok := asMap(item)
		if !ok {
			return false // 旧字符串列表需要迁移为 {value, steps}
		}
		state, _ := m["value"].(string)
		if state == "" {
			continue
		}
		if !sameSet(stringList(m["steps"]), want[state]) {
			return false
		}
	}
	return true
}

// syncNestedField 在 top-level objectKey 块内设置字段（块风格列表）。
func syncNestedField(path, objectKey, field string, values []string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	objStart := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == objectKey+":" {
			objStart = i
			break
		}
	}
	if objStart < 0 {
		return false, fmt.Errorf("%s: object %s not found", path, objectKey)
	}
	end := len(lines)
	for i := objStart + 1; i < len(lines); i++ {
		if lines[i] != "" && !strings.HasPrefix(lines[i], " ") {
			end = i
			break
		}
	}
	rendered := []string{"  " + field + ":"}
	if len(values) == 0 {
		rendered = []string{"  " + field + ": []"}
	} else {
		for _, value := range values {
			rendered = append(rendered, "    - "+value)
		}
	}
	for i := objStart + 1; i < end; i++ {
		trim := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trim, field+":") {
			j := i + 1
			for j < end {
				if strings.TrimSpace(lines[j]) == "" {
					j++
					continue
				}
				indent := len(lines[j]) - len(strings.TrimLeft(lines[j], " "))
				if indent <= 2 {
					break
				}
				j++
			}
			if sameLines(lines[i:j], rendered) {
				return false, nil
			}
			lines = append(lines[:i], append(rendered, lines[j:]...)...)
			return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
		}
	}
	lines = append(lines[:objStart+1], append(rendered, lines[objStart+1:]...)...)
	return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// syncItemField 在 listKey 列表中找到 itemKey=itemValue 的块，
// 替换或插入 field 行（flow list）。
func syncItemField(path, listKey, itemKey, itemValue, field string, values []string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	text := strings.TrimSuffix(string(b), "\n")
	lines := strings.Split(text, "\n")
	listStart := -1
	for i, line := range lines {
		if line == listKey+":" {
			listStart = i
			break
		}
	}
	if listStart < 0 {
		return false, fmt.Errorf("%s: list %s not found", path, listKey)
	}
	itemStart := -1
	for i := listStart + 1; i < len(lines); i++ {
		trim := strings.TrimPrefix(lines[i], "  - ")
		if strings.HasPrefix(trim, itemKey+": ") && strings.TrimSpace(strings.TrimPrefix(trim, itemKey+": ")) == itemValue {
			itemStart = i
			break
		}
		if strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(lines[i], " ") {
			break
		}
	}
	if itemStart < 0 {
		return false, fmt.Errorf("%s: item %s=%s not found", path, itemKey, itemValue)
	}
	itemEnd := len(lines)
	for i := itemStart + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "  - ") || (strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(lines[i], " ")) {
			itemEnd = i
			break
		}
	}
	fieldLine := -1
	for i := itemStart + 1; i < itemEnd; i++ {
		if strings.HasPrefix(lines[i], "    "+field+":") {
			fieldLine = i
			break
		}
	}
	rendered := "    " + field + ": " + renderFlowList(values)
	if fieldLine >= 0 {
		if lines[fieldLine] == rendered {
			return false, nil
		}
		j := fieldLine + 1
		for j < itemEnd {
			if strings.TrimSpace(lines[j]) == "" {
				j++
				continue
			}
			indent := len(lines[j]) - len(strings.TrimLeft(lines[j], " "))
			if indent <= 4 {
				break
			}
			j++
		}
		if j > fieldLine+1 {
			lines = append(lines[:fieldLine], append([]string{rendered}, lines[j:]...)...)
		} else {
			lines[fieldLine] = rendered
		}
	} else {
		anchor := "summary:"
		switch field {
		case "used_by":
			anchor = ""
		case "implemented_by":
			anchor = "on_violation:"
		case "consumed_by", "consumers":
			anchor = "emitted_by:"
		case "emitted_by":
			anchor = "service:"
		}
		insert := itemEnd
		if anchor != "" {
			for i := itemStart + 1; i < itemEnd; i++ {
				if strings.HasPrefix(lines[i], "    "+anchor) {
					insert = i + 1
					break
				}
			}
		}
		lines = append(lines[:insert], append([]string{rendered}, lines[insert:]...)...)
	}
	out := strings.Join(lines, "\n") + "\n"
	if out == string(b) {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(out), 0o644)
}

// syncItemNestedField 在 listKey 列表中找到 itemKey=itemValue 的块，
// 在其 parentKey 子对象内设置 field 行（flow list）。
func syncItemNestedField(path, listKey, itemKey, itemValue, parentKey, field string, values []string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	text := strings.TrimSuffix(string(b), "\n")
	lines := strings.Split(text, "\n")
	listStart := -1
	for i, line := range lines {
		if line == listKey+":" {
			listStart = i
			break
		}
	}
	if listStart < 0 {
		return false, fmt.Errorf("%s: list %s not found", path, listKey)
	}
	itemStart := -1
	for i := listStart + 1; i < len(lines); i++ {
		trim := strings.TrimPrefix(lines[i], "  - ")
		if strings.HasPrefix(trim, itemKey+": ") && strings.TrimSpace(strings.TrimPrefix(trim, itemKey+": ")) == itemValue {
			itemStart = i
			break
		}
		if strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(lines[i], " ") {
			break
		}
	}
	if itemStart < 0 {
		return false, fmt.Errorf("%s: item %s=%s not found", path, itemKey, itemValue)
	}
	itemEnd := len(lines)
	for i := itemStart + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "  - ") || (strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(lines[i], " ")) {
			itemEnd = i
			break
		}
	}
	parentStart := -1
	for i := itemStart + 1; i < itemEnd; i++ {
		if strings.HasPrefix(lines[i], "    "+parentKey+":") {
			parentStart = i
			break
		}
	}
	if parentStart < 0 {
		return false, fmt.Errorf("%s: %s.%s not found", path, itemKey, parentKey)
	}
	parentEnd := itemEnd
	for i := parentStart + 1; i < itemEnd; i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		indent := len(lines[i]) - len(strings.TrimLeft(lines[i], " "))
		if indent <= 4 {
			parentEnd = i
			break
		}
	}
	fieldLine := -1
	for i := parentStart + 1; i < parentEnd; i++ {
		if strings.HasPrefix(lines[i], "      "+field+":") {
			fieldLine = i
			break
		}
	}
	rendered := []string{"      " + field + ": []"}
	if len(values) > 0 {
		rendered = []string{"      " + field + ":"}
		for _, value := range values {
			rendered = append(rendered, "        - "+value)
		}
	}
	if fieldLine >= 0 {
		j := fieldLine + 1
		for j < parentEnd {
			// 空行属于文件格式，不并入字段块，避免生成时吞掉用户保留的分隔行。
			if strings.TrimSpace(lines[j]) == "" {
				break
			}
			indent := len(lines[j]) - len(strings.TrimLeft(lines[j], " "))
			if indent <= 6 {
				break
			}
			j++
		}
		if sameLines(lines[fieldLine:j], rendered) {
			return false, nil
		}
		lines = append(lines[:fieldLine], append(rendered, lines[j:]...)...)
	} else {
		lines = append(lines[:parentEnd], append(rendered, lines[parentEnd:]...)...)
	}
	out := strings.Join(lines, "\n") + "\n"
	if out == string(b) {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(out), 0o644)
}

// syncItemFieldBlock 在 listKey 列表中找到 itemKey=itemValue 的块，
// 以块风格替换或插入字段（每项一行），用于 transitions[].implemented_by。
func syncItemFieldBlock(path, listKey, itemKey, itemValue, field string, values []string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	text := strings.TrimSuffix(string(b), "\n")
	lines := strings.Split(text, "\n")
	listStart := -1
	for i, line := range lines {
		if line == listKey+":" {
			listStart = i
			break
		}
	}
	if listStart < 0 {
		return false, fmt.Errorf("%s: list %s not found", path, listKey)
	}
	itemStart := -1
	for i := listStart + 1; i < len(lines); i++ {
		if isFlowItemStart(lines[i]) {
			joined := lines[i]
			end := i
			open := strings.Index(joined, "{")
			for flowClose(joined, open) < 0 && end+1 < len(lines) {
				end++
				joined += "\n" + lines[end]
			}
			if flowClose(joined, open) < 0 {
				return false, fmt.Errorf("%s: unterminated flow mapping starting at line %d", path, i+1)
			}
			newText, matched, err := syncFlowText(joined, itemKey, itemValue, field, values)
			if err != nil {
				return false, err
			}
			if matched {
				if newText == joined {
					return false, nil
				}
				replaced := strings.Split(newText, "\n")
				lines = append(lines[:i], append(replaced, lines[end+1:]...)...)
				out := strings.Join(lines, "\n") + "\n"
				if out == string(b) {
					return false, nil
				}
				return true, os.WriteFile(path, []byte(out), 0o644)
			}
			i = end
			continue
		}
		trim := strings.TrimPrefix(lines[i], "  - ")
		if strings.HasPrefix(trim, itemKey+": ") && strings.TrimSpace(strings.TrimPrefix(trim, itemKey+": ")) == itemValue {
			itemStart = i
			break
		}
		if strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(lines[i], " ") {
			break
		}
	}
	if itemStart < 0 {
		return false, fmt.Errorf("%s: item %s=%s not found", path, itemKey, itemValue)
	}
	itemEnd := len(lines)
	for i := itemStart + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "  - ") || (strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(lines[i], " ")) {
			itemEnd = i
			break
		}
	}
	rendered := []string{"    " + field + ":"}
	if len(values) == 0 {
		rendered = []string{"    " + field + ": []"}
	} else {
		for _, value := range values {
			rendered = append(rendered, "      - "+value)
		}
	}
	if field == "used_by" && itemEnd < len(lines) {
		rendered = append(rendered, "")
	}
	fieldLine := -1
	for i := itemStart + 1; i < itemEnd; i++ {
		if strings.HasPrefix(lines[i], "    "+field+":") {
			fieldLine = i
			break
		}
	}
	if fieldLine >= 0 {
		j := fieldLine + 1
		for j < itemEnd {
			if strings.TrimSpace(lines[j]) == "" {
				j++
				continue
			}
			indent := len(lines[j]) - len(strings.TrimLeft(lines[j], " "))
			if indent <= 4 {
				break
			}
			j++
		}
		if sameLines(lines[fieldLine:j], rendered) {
			return false, nil
		}
		lines = append(lines[:fieldLine], append(rendered, lines[j:]...)...)
	} else {
		lines = append(lines[:itemEnd], append(rendered, lines[itemEnd:]...)...)
	}
	out := strings.Join(lines, "\n") + "\n"
	if out == string(b) {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(out), 0o644)
}

// syncFlowText 处理 flow mapping 列表项（单行或多行）：- { name: x, used_by: [] }。
// 找到 itemKey=itemValue 的项后，替换或插入 field；保留其他内容、缩进与行尾注释。
func syncFlowText(text, itemKey, itemValue, field string, values []string) (string, bool, error) {
	open := strings.Index(text, "{")
	if open < 0 || !isFlowItemStart(text) {
		return text, false, nil
	}
	close := flowClose(text, open)
	if close < 0 {
		return text, false, nil
	}
	body := text[open+1 : close]
	entries := flowEntries(body)
	matched := false
	for _, e := range entries {
		if flowScalar(e.key) == itemKey && flowScalar(e.value) == itemValue {
			matched = true
			break
		}
	}
	if !matched {
		return text, false, nil
	}
	rendered := renderFlowList(values)
	for _, e := range entries {
		if flowScalar(e.key) == field {
			newBody := body[:e.valueStart] + rendered + body[e.valueEnd:]
			return text[:open+1] + newBody + text[close:], true, nil
		}
	}
	trimmed := strings.TrimRight(body, " \t\r\n")
	trailing := body[len(trimmed):]
	insert := field + ": " + rendered
	if strings.TrimSpace(trimmed) != "" {
		if strings.HasSuffix(strings.TrimSpace(trimmed), ",") {
			insert = " " + insert
		} else {
			insert = ", " + insert
		}
	}
	return text[:open+1] + trimmed + insert + trailing + text[close:], true, nil
}

// isFlowItemStart 判断文本是否以列表项 + flow mapping 开始，允许 - 与 { 之间有空格。
func isFlowItemStart(s string) bool {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "-") {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(s[1:]), "{")
}

// flowClose 返回与 open 处 { 匹配的 } 下标；支持嵌套与引号。
func flowClose(s string, open int) int {
	depth := 0
	var quote byte
	for i := open; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if quote == '"' && c == '\\' {
				i++
				continue
			}
			if c == quote {
				if quote == '\'' && i+1 < len(s) && s[i+1] == '\'' {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

type flowEntry struct {
	start, end           int
	valueStart, valueEnd int
	key, value           string
}

// flowEntries 按顶层逗号切分 flow mapping 内容，忽略嵌套 {} / [] 与引号内的逗号。
func flowEntries(body string) []flowEntry {
	var out []flowEntry
	start := 0
	depth := 0
	var quote byte
	for i := 0; i < len(body); i++ {
		c := body[i]
		if quote != 0 {
			if quote == '"' && c == '\\' {
				i++
				continue
			}
			if c == quote {
				if quote == '\'' && i+1 < len(body) && body[i+1] == '\'' {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '{', '[':
			depth++
		case '}', ']':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				if e, ok := parseFlowEntry(body, start, i); ok {
					out = append(out, e)
				}
				start = i + 1
			}
		}
	}
	if e, ok := parseFlowEntry(body, start, len(body)); ok {
		out = append(out, e)
	}
	return out
}

func parseFlowEntry(body string, start, end int) (flowEntry, bool) {
	depth := 0
	var quote byte
	colon := -1
	for i := start; i < end; i++ {
		c := body[i]
		if quote != 0 {
			if quote == '"' && c == '\\' {
				i++
				continue
			}
			if c == quote {
				if quote == '\'' && i+1 < end && body[i+1] == '\'' {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '{', '[':
			depth++
		case '}', ']':
			if depth > 0 {
				depth--
			}
		case ':':
			if depth == 0 {
				colon = i
				i = end
			}
		}
	}
	if colon < 0 {
		return flowEntry{}, false
	}
	key := strings.TrimSpace(body[start:colon])
	if key == "" {
		return flowEntry{}, false
	}
	valueStart := colon + 1
	for valueStart < end && (body[valueStart] == ' ' || body[valueStart] == '\t' || body[valueStart] == '\n' || body[valueStart] == '\r') {
		valueStart++
	}
	valueEnd := end
	for valueEnd > valueStart && (body[valueEnd-1] == ' ' || body[valueEnd-1] == '\t' || body[valueEnd-1] == '\n' || body[valueEnd-1] == '\r') {
		valueEnd--
	}
	return flowEntry{start: start, end: end, valueStart: valueStart, valueEnd: valueEnd, key: key, value: body[valueStart:valueEnd]}, true
}

func flowScalar(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func sameLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func renderFlowList(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	return "[ " + strings.Join(values, ", ") + " ]"
}

// expandInlineStepRules 把 `rules: [ { rule: ..., implemented_by: [] } ]` 展开为 block 列表。
func expandInlineStepRules(line string) ([]string, error) {
	body := strings.TrimSpace(strings.TrimPrefix(line, "        rules:"))
	if !strings.HasPrefix(body, "[") || !strings.HasSuffix(body, "]") {
		return nil, fmt.Errorf("unsupported rules syntax")
	}
	items := splitFlowList(body[1 : len(body)-1])
	if len(items) == 0 {
		return nil, fmt.Errorf("empty rules list")
	}
	out := []string{"        rules:"}
	for _, raw := range items {
		item := strings.TrimSpace(raw)
		if !strings.HasPrefix(item, "{") || !strings.HasSuffix(item, "}") {
			return nil, fmt.Errorf("rule item must be a flow mapping")
		}
		ruleID := ""
		impl := "[]"
		for _, entry := range flowEntries(item[1 : len(item)-1]) {
			switch flowScalar(entry.key) {
			case "rule":
				ruleID = flowScalar(entry.value)
			case "implemented_by":
				impl = strings.TrimSpace(entry.value)
			}
		}
		if ruleID == "" {
			return nil, fmt.Errorf("rule item missing rule")
		}
		out = append(out, "          - rule: "+ruleID, "            implemented_by: "+impl)
	}
	return out, nil
}

// splitFlowList 按顶层逗号切分 flow 列表内容，忽略嵌套 [] / {} 与引号内的逗号。
func splitFlowList(body string) []string {
	var out []string
	start, depth := 0, 0
	var quote byte
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
		case c == ',' && depth == 0:
			out = append(out, body[start:i])
			start = i + 1
		}
	}
	out = append(out, body[start:])
	return out
}

// syncStepRuleField 写回 operations[].steps[].rules[].implemented_by，保留原有缩进。
func syncStepRuleField(path, operationID, stepID, ruleID string, values []string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	opStart := -1
	for i, line := range lines {
		if line != "operations:" {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], "  - id: ") && strings.TrimSpace(strings.TrimPrefix(lines[j], "  - id: ")) == operationID {
				opStart = j
				break
			}
			if strings.TrimSpace(lines[j]) != "" && !strings.HasPrefix(lines[j], " ") {
				break
			}
		}
		break
	}
	if opStart < 0 {
		return false, fmt.Errorf("%s: operation %s not found", path, operationID)
	}
	opEnd := len(lines)
	for j := opStart + 1; j < len(lines); j++ {
		if strings.HasPrefix(lines[j], "  - ") || (strings.TrimSpace(lines[j]) != "" && !strings.HasPrefix(lines[j], " ")) {
			opEnd = j
			break
		}
	}
	stepsStart := -1
	for j := opStart + 1; j < opEnd; j++ {
		if lines[j] == "    steps:" {
			stepsStart = j
			break
		}
	}
	if stepsStart < 0 {
		return false, fmt.Errorf("%s: operation %s has no steps list", path, operationID)
	}
	stepStart := -1
	for j := stepsStart + 1; j < opEnd; j++ {
		if strings.HasPrefix(lines[j], "      - id: ") && strings.TrimSpace(strings.TrimPrefix(lines[j], "      - id: ")) == stepID {
			stepStart = j
			break
		}
		if strings.TrimSpace(lines[j]) != "" && len(lines[j])-len(strings.TrimLeft(lines[j], " ")) < 6 {
			break
		}
	}
	if stepStart < 0 {
		return false, fmt.Errorf("%s: operation %s step %s not found", path, operationID, stepID)
	}
	stepEnd := opEnd
	for j := stepStart + 1; j < opEnd; j++ {
		if strings.HasPrefix(lines[j], "      - ") || (strings.TrimSpace(lines[j]) != "" && len(lines[j])-len(strings.TrimLeft(lines[j], " ")) <= 6) {
			stepEnd = j
			break
		}
	}
	rulesStart := -1
	for j := stepStart + 1; j < stepEnd; j++ {
		if strings.HasPrefix(lines[j], "        rules:") {
			rulesStart = j
			break
		}
	}
	if rulesStart < 0 {
		return false, fmt.Errorf("%s: operation %s step %s has no rules list", path, operationID, stepID)
	}
	if lines[rulesStart] != "        rules:" {
		expanded, err := expandInlineStepRules(lines[rulesStart])
		if err != nil {
			return false, fmt.Errorf("%s: operation %s step %s: %w", path, operationID, stepID, err)
		}
		lines = append(lines[:rulesStart], append(expanded, lines[rulesStart+1:]...)...)
		stepEnd += len(expanded) - 1
	}
	ruleStart := -1
	for j := rulesStart + 1; j < stepEnd; j++ {
		if strings.HasPrefix(lines[j], "          - rule: ") && strings.TrimSpace(strings.TrimPrefix(lines[j], "          - rule: ")) == ruleID {
			ruleStart = j
			break
		}
		if strings.TrimSpace(lines[j]) != "" && len(lines[j])-len(strings.TrimLeft(lines[j], " ")) < 10 {
			break
		}
	}
	if ruleStart < 0 {
		return false, fmt.Errorf("%s: operation %s step %s rule %s not found", path, operationID, stepID, ruleID)
	}
	itemEnd := stepEnd
	for j := ruleStart + 1; j < stepEnd; j++ {
		if strings.HasPrefix(lines[j], "          - ") || (strings.TrimSpace(lines[j]) != "" && len(lines[j])-len(strings.TrimLeft(lines[j], " ")) <= 10) {
			itemEnd = j
			break
		}
	}
	rendered := "            implemented_by: " + renderFlowList(values)
	fieldLine := -1
	for j := ruleStart + 1; j < itemEnd; j++ {
		if strings.HasPrefix(lines[j], "            implemented_by:") {
			fieldLine = j
			break
		}
	}
	if fieldLine >= 0 {
		end := fieldLine + 1
		for end < itemEnd {
			if strings.TrimSpace(lines[end]) == "" {
				end++
				continue
			}
			if len(lines[end])-len(strings.TrimLeft(lines[end], " ")) <= 12 {
				break
			}
			end++
		}
		if fieldLine == end-1 && lines[fieldLine] == rendered {
			return false, nil
		}
		lines = append(lines[:fieldLine], append([]string{rendered}, lines[end:]...)...)
	} else {
		lines = append(lines[:ruleStart+1], append([]string{rendered}, lines[ruleStart+1:]...)...)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return false, err
	}
	return true, nil
}
