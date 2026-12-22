// anchors.go 从 service steps 反向生成 rules/lifecycles/queues 的实现锚点。
//
// 生成物：feature.flows 的 operations[].implemented_by / steps[].rules[].implemented_by / rules[].used_by、
// cap.services.services[].used_by、cap.lifecycles 的 create.services/destroy.services/transitions[].implemented_by、
// cap.queues 的 queues[].emitted_by / cap.crons 的 start_by / stop_by、platform.errors.errors[].used_by。
// checker 负责结构，gen-graph 负责一致性。
package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
	"github.com/yourorg/web-seed/scripts/cmd/internal/serviceplan"
	"github.com/yourorg/web-seed/scripts/cmd/internal/stepclosure"
)

// httpOperationAnchor 定位一个 HTTP operation，供 gen-graph 写回 used_by。
type httpOperationAnchor struct {
	File     string
	Client   string
	Version  string
	Business string
	Method   string
	ID       string
}

// lifecycleSubjectValue 是生命周期 subjects 的生成项。
type lifecycleSubjectValue struct {
	ID     string
	Entity string
	Field  string
}

// lifecycleFileAction 是生命周期文件里的一个动作，供 Write/Check 定位。
type lifecycleFileAction struct {
	id   string
	name string
	kind string // create / destroy / transition
}

// Anchors 保存 service step 对 rules / lifecycles / queues / crons 的反向索引。
type Anchors struct {
	LifecycleSteps map[string][]string
	Messages       map[string][]string
	CronStarts     map[string][]string
	CronStops      map[string][]string
	ServiceUsedBy  map[string][]string
	ServiceMounts  map[string]serviceplan.Mount

	FlowRuleUsedBy      map[string][]string
	ServiceRuleUsedBy   map[string][]string
	FlowOperationUsedBy map[string][]string
	ErrorUsedBy         map[string][]i18nusage.Ref
	MountServices       map[string][]string
	MountFlows          map[string][]string
	MountProtocols      map[string]string
	HTTPOperationUsedBy map[string][]string
	HTTPOperations      []httpOperationAnchor
	LifecycleStates     map[string][]string
	LifecycleSubjects   map[string][]lifecycleSubjectValue

	RuleFiles      map[string][]string
	OperationFiles map[string][]string
	LifecycleFiles map[string][]lifecycleFileAction
	LifecycleGates map[string][]string
	QueueFiles     map[string][]string
	CronFiles      map[string][]string
	ErrorFiles     map[string][]string
	ProtocolFiles  []string
	StepClosure    *stepclosure.Model
}

func newAnchors() *Anchors {
	return &Anchors{
		LifecycleSteps:      map[string][]string{},
		Messages:            map[string][]string{},
		CronStarts:          map[string][]string{},
		CronStops:           map[string][]string{},
		ServiceUsedBy:       map[string][]string{},
		ServiceMounts:       map[string]serviceplan.Mount{},
		FlowRuleUsedBy:      map[string][]string{},
		ServiceRuleUsedBy:   map[string][]string{},
		FlowOperationUsedBy: map[string][]string{},
		ErrorUsedBy:         map[string][]i18nusage.Ref{},
		MountServices:       map[string][]string{},
		MountFlows:          map[string][]string{},
		MountProtocols:      map[string]string{},
		HTTPOperationUsedBy: map[string][]string{},
		HTTPOperations:      []httpOperationAnchor{},
		LifecycleStates:     map[string][]string{},
		LifecycleSubjects:   map[string][]lifecycleSubjectValue{},
		RuleFiles:           map[string][]string{},
		OperationFiles:      map[string][]string{},
		LifecycleFiles:      map[string][]lifecycleFileAction{},
		LifecycleGates:      map[string][]string{},
		QueueFiles:          map[string][]string{},
		CronFiles:           map[string][]string{},
		ErrorFiles:          map[string][]string{},
	}
}

func (a *Anchors) addLifecycleStep(actionID, stepID string) {
	if actionID == "" || stepID == "" {
		return
	}
	if !contains(a.LifecycleSteps[actionID], stepID) {
		a.LifecycleSteps[actionID] = append(a.LifecycleSteps[actionID], stepID)
	}
}

func (a *Anchors) addLifecycleGate(gateID, stepID string) {
	if gateID == "" || stepID == "" {
		return
	}
	if !contains(a.LifecycleGates[gateID], stepID) {
		a.LifecycleGates[gateID] = append(a.LifecycleGates[gateID], stepID)
	}
}

func addRef(m map[string][]string, id, stepID string) {
	if id == "" || contains(m[id], stepID) {
		return
	}
	m[id] = append(m[id], stepID)
}

func (a *Anchors) addMessage(queueID, stepID string) {
	addRef(a.Messages, queueID, stepID)
}

func (a *Anchors) addCronStart(cronID, stepID string) {
	addRef(a.CronStarts, contractid.CronID(cronID), stepID)
}

func (a *Anchors) addCronStop(cronID, stepID string) {
	addRef(a.CronStops, contractid.CronID(cronID), stepID)
}

// cronStartValues 返回 platform.inits backend 方法与外部 cron_start step。
func (a *Anchors) cronStartValues(cronID string) []string {
	return uniqueSorted(append([]string{}, a.CronStarts[cronID]...))
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

// errorFileModule 把错误文件名映射为全路径 ID 的模块段：_base.yaml → base。
func errorFileModule(file string) string {
	stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if stem == "_base" {
		return "base"
	}
	return stem
}

// computeAnchors 扫描 services 的 steps，并登记 rules/states/queues 的文件归属。
func computeAnchors(root string, serviceTarget scanTarget) (*Anchors, error) {
	a := newAnchors()
	model, err := loadStepClosure(root, serviceTarget)
	if err != nil {
		return nil, err
	}
	a.StepClosure = model
	var serviceDocs []serviceplan.Document
	for _, f := range glob(root, filepath.Join(serviceTarget.dir, serviceTarget.glob)) {
		doc, err := loadYAML(f)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		if fileID == "" {
			continue
		}
		serviceDocs = append(serviceDocs, serviceplan.Document{FileID: fileID, Rel: rel(root, f), Doc: doc})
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
				for _, lc := range parseStepLifecycleRefs(step["lifecycles"]) {
					if strings.Contains(lc, ".gates.") {
						a.addLifecycleGate(lc, fullStepID)
						continue
					}
					a.addLifecycleStep(lc, fullStepID)
				}
				for _, ruleID := range stringList(step["rules"]) {
					if ruleID != "" {
						a.ServiceRuleUsedBy[ruleID] = append(a.ServiceRuleUsedBy[ruleID], fullStepID)
					}
				}
				switch kind, _ := step["kind"].(string); kind {
				case "queue":
					if queueID := stringValue(step["queue"]); queueID != "" {
						a.addMessage(queueID, fullStepID)
					}
				case "cron_start":
					if cronID := stringValue(step["cron"]); cronID != "" {
						a.addCronStart(cronID, fullStepID)
					}
				case "cron_stop":
					if cronID := stringValue(step["cron"]); cronID != "" {
						a.addCronStop(cronID, fullStepID)
					}
				case "service":
					if ref, _ := step["service"].(string); ref != "" {
						a.ServiceUsedBy[ref] = append(a.ServiceUsedBy[ref], serviceID)
					}
				}
			}
		}
	}
	if a.StepClosure != nil {
		// platform.access.audits.backend[].event 由 HTTP audits 中间件投递（不再由 service step 投递）。
		if accessDoc, err := loadYAML(filepath.Join(root, "contracts/platform/access.yaml")); err == nil {
			audits, _ := asMap(accessDoc["audits"])
			for _, rawAudit := range asList(audits["backend"]) {
				audit, _ := asMap(rawAudit)
				if event := stringValue(audit["event"]); strings.HasPrefix(event, "cap.queues.") {
					a.addMessage(event, "platform.protocol.http.middleware.audits")
				}
			}
		}
		// queues.emitted_by 允许任意 platform.protocol.http.* 声明；保留这些手写条目，不作为漂移删除。
		if queueDoc, err := loadYAML(filepath.Join(root, "contracts/capabilities/queues.yaml")); err == nil {
			for _, rawQueue := range asList(queueDoc["queues"]) {
				queue, _ := asMap(rawQueue)
				queueID := stringValue(queue["id"])
				if queueID == "" {
					continue
				}
				for _, emitter := range stringList(queue["emitted_by"]) {
					if strings.HasPrefix(emitter, "platform.protocol.http.") {
						a.addMessage(contractid.QueueID(queueID), emitter)
					}
				}
			}
		}
	}
	flowProtocolSteps := map[string][]string{}
	if flowTarget, err := resolveTarget(root, "feature.flows"); err == nil {
		for _, f := range glob(root, filepath.Join(flowTarget.dir, flowTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			flowID, _ := doc["id"].(string)
			for _, rawOp := range asList(doc["operations"]) {
				operation, _ := asMap(rawOp)
				opID, _ := operation["id"].(string)
				if flowID == "" || opID == "" {
					continue
				}
				for _, rawStep := range asList(operation["steps"]) {
					step, _ := asMap(rawStep)
					protocol := stringValue(step["protocol"])
					stepID := stringValue(step["id"])
					if protocol == "" || stepID == "" {
						continue
					}
					fullStepID := flowID + ".operations." + opID + ".steps." + stepID
					flowProtocolSteps[protocol] = append(flowProtocolSteps[protocol], fullStepID)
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
			fileID, _ := doc["id"].(string)
			if fileID != "" {
				a.ProtocolFiles = append(a.ProtocolFiles, fileID)
			}
			relFile := rel(root, f)
			mountServices := map[string]bool{}
			mountFlows := map[string]bool{}
			paths, _ := asMap(doc["paths"])
			contractid.ForEachHTTPOperation(paths, func(client, version, business, method string, op map[string]any) {
				svc, _ := op["service"].(string)
				cid, _ := op["id"].(string)
				if contract, ok := asMap(op["contract"]); ok {
					svc, _ = contract["service"].(string)
					cid, _ = contract["id"].(string)
				}
				if svc != "" && cid != "" {
					a.ServiceUsedBy[svc] = append(a.ServiceUsedBy[svc], cid)
					a.MountProtocols[svc] = cid
					mountServices[svc] = true
					usedBy := uniqueSorted(flowProtocolSteps[cid])
					a.HTTPOperationUsedBy[cid] = usedBy
					for _, stepID := range usedBy {
						mountFlows[stepID] = true
					}
					a.HTTPOperations = append(a.HTTPOperations, httpOperationAnchor{File: relFile, Client: client, Version: version, Business: business, Method: method, ID: cid})
				}
			})
			services := make([]string, 0, len(mountServices))
			for service := range mountServices {
				services = append(services, service)
			}
			sort.Strings(services)
			a.MountServices[relFile] = services
			flows := make([]string, 0, len(mountFlows))
			for stepID := range mountFlows {
				flows = append(flows, stepID)
			}
			sort.Strings(flows)
			a.MountFlows[relFile] = flows
		}
	}
	if queuesTarget, err := resolveSingletonTarget(root, "cap.queues"); err == nil {
		doc, err := loadYAML(filepath.Join(root, queuesTarget.dir, queuesTarget.glob))
		if err != nil {
			return nil, err
		}
		for _, raw := range asList(doc["queues"]) {
			queue, _ := asMap(raw)
			queueID, _ := queue["id"].(string)
			for _, rawConsumer := range asList(queue["consumers"]) {
				consumer, _ := asMap(rawConsumer)
				svc, _ := consumer["service"].(string)
				if svc != "" && queueID != "" {
					consumerID, _ := consumer["id"].(string)
					a.ServiceUsedBy[svc] = append(a.ServiceUsedBy[svc], contractid.QueueConsumerID(queueID, consumerID))
				}
			}
		}
	}
	if cronTarget, err := resolveSingletonTarget(root, "cap.crons"); err == nil {
		doc, err := loadYAML(filepath.Join(root, cronTarget.dir, cronTarget.glob))
		if err != nil {
			return nil, err
		}
		relFile := rel(root, filepath.Join(root, cronTarget.dir, cronTarget.glob))
		for _, raw := range asList(doc["crons"]) {
			item, _ := asMap(raw)
			svc, _ := item["service"].(string)
			id, _ := item["id"].(string)
			if svc != "" && id != "" {
				a.ServiceUsedBy[svc] = append(a.ServiceUsedBy[svc], contractid.CronID(id))
			}
			if id != "" {
				a.CronFiles[relFile] = append(a.CronFiles[relFile], id)
			}
		}
	}
	for id := range a.LifecycleSteps {
		a.LifecycleSteps[id] = uniqueSorted(a.LifecycleSteps[id])
	}
	for id := range a.Messages {
		a.Messages[id] = uniqueSorted(a.Messages[id])
	}
	for id := range a.CronStarts {
		a.CronStarts[id] = uniqueSorted(a.CronStarts[id])
	}
	for id := range a.CronStops {
		a.CronStops[id] = uniqueSorted(a.CronStops[id])
	}
	if initsTarget, err := resolveSingletonTarget(root, "platform.inits"); err == nil {
		initsPath := filepath.Join(root, initsTarget.dir, initsTarget.glob)
		doc, err := loadYAML(initsPath)
		if err != nil {
			return nil, err
		}
		for _, raw := range asList(doc["backend"]) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if id == "" {
				continue
			}
			methodID := contractid.PathID("platform.inits", "backend", id)
			if cron := stringValue(item["cron"]); cron != "" {
				a.addCronStart(cron, methodID)
			}
			if service := stringValue(item["service"]); service != "" {
				a.ServiceUsedBy[service] = append(a.ServiceUsedBy[service], methodID)
			}
		}
	}
	for id := range a.ServiceUsedBy {
		a.ServiceUsedBy[id] = uniqueSorted(a.ServiceUsedBy[id])
	}
	for id := range a.ErrorUsedBy {
		a.ErrorUsedBy[id] = mergeRefs(a.ErrorUsedBy[id])
	}
	plan := serviceplan.Analyze(serviceDocs, nil)
	for _, f := range glob(root, filepath.Join(serviceTarget.dir, serviceTarget.glob)) {
		doc, err := loadYAML(f)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		if mount, ok := plan.Mounts[fileID]; ok {
			a.ServiceMounts[rel(root, f)] = mount
		}
	}

	pageOperationPages := pageOperationConsumers(root)

	// 登记 flow 规则/operation 文件归属与引用反向索引。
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
				a.FlowOperationUsedBy[fullOperationID] = append(a.FlowOperationUsedBy[fullOperationID], pageOperationPages[fullOperationID]...)
				for _, rawStep := range asList(operation["steps"]) {
					step, _ := asMap(rawStep)
					stepID, _ := step["id"].(string)
					if stepID == "" {
						continue
					}
					fullStepID := fullOperationID + ".steps." + stepID
					for _, lc := range parseStepLifecycleRefs(step["lifecycles"]) {
						if strings.Contains(lc, ".gates.") {
							a.addLifecycleGate(lc, fullStepID)
							continue
						}
						a.addLifecycleStep(lc, fullStepID)
					}
					for _, ruleID := range stringList(step["rules"]) {
						if ruleID != "" {
							a.FlowRuleUsedBy[ruleID] = append(a.FlowRuleUsedBy[ruleID], fullStepID)
						}
					}
				}
			}
		}
	}
	if errorTarget, err := resolveTarget(root, "platform.errors"); err == nil {
		usage, err := i18nusage.ScanReferences(root, i18nusage.ErrorRefRe, []string{
			filepath.Join(root, errorTarget.dir),
			filepath.Join(root, "contracts/platform/i18n"),
		})
		if err != nil {
			return nil, err
		}
		for _, f := range glob(root, filepath.Join(errorTarget.dir, errorTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			relFile := rel(root, f)
			module := errorFileModule(f)
			for _, raw := range asList(doc["errors"]) {
				item, _ := asMap(raw)
				id, _ := item["id"].(string)
				if id == "" {
					continue
				}
				full := contractid.ErrorID(module, id)
				a.ErrorUsedBy[full] = usage[full]
				a.ErrorFiles[relFile] = append(a.ErrorFiles[relFile], full)
			}
		}
	}
	if queuesTarget, err := resolveSingletonTarget(root, "cap.queues"); err == nil {
		doc, err := loadYAML(filepath.Join(root, queuesTarget.dir, queuesTarget.glob))
		if err != nil {
			return nil, err
		}
		relFile := rel(root, filepath.Join(root, queuesTarget.dir, queuesTarget.glob))
		for _, raw := range asList(doc["queues"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id != "" {
				a.QueueFiles[relFile] = append(a.QueueFiles[relFile], id)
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
			relFile := rel(root, f)
			fileID, _ := doc["id"].(string)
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
			for _, raw := range asList(doc["gates"]) {
				item, _ := asMap(raw)
				name, _ := item["id"].(string)
				if name == "" {
					continue
				}
				actionID := fileID + ".gates." + name
				a.LifecycleFiles[relFile] = append(a.LifecycleFiles[relFile], lifecycleFileAction{id: actionID, name: name, kind: "gate"})
			}
		}
	}
	if enumTarget, err := resolveTarget(root, "data.enums"); err == nil {
		enumValues := map[string][]string{}
		for _, f := range glob(root, filepath.Join(enumTarget.dir, enumTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			fileID, _ := doc["id"].(string)
			for _, raw := range asList(doc["enums"]) {
				item, _ := asMap(raw)
				id := stringValue(item["id"])
				if id == "" {
					continue
				}
				type codeValue struct {
					code  int64
					value string
				}
				vals := []codeValue{}
				for _, rawV := range asList(item["values"]) {
					v, _ := asMap(rawV)
					value := stringValue(v["value"])
					if value == "" {
						continue
					}
					code := int64(0)
					switch n := v["code"].(type) {
					case int:
						code = int64(n)
					case int64:
						code = n
					case float64:
						code = int64(n)
					}
					vals = append(vals, codeValue{code: code, value: value})
				}
				sort.SliceStable(vals, func(i, j int) bool { return vals[i].code < vals[j].code })
				list := make([]string, 0, len(vals))
				for _, v := range vals {
					list = append(list, v.value)
				}
				enumValues[fileID+".enums."+id] = list
			}
		}
		enumSubjects := map[string][]lifecycleSubjectValue{}
		if entityTarget, err := resolveTarget(root, "data.entities"); err == nil {
			for _, f := range glob(root, filepath.Join(entityTarget.dir, entityTarget.glob)) {
				if filepath.Base(f) == "_base.yaml" {
					continue
				}
				doc, err := loadYAML(f)
				if err != nil {
					return nil, err
				}
				entityID, _ := doc["id"].(string)
				if entityID == "" {
					continue
				}
				short := strings.TrimPrefix(entityID, "data.entities.")
				for _, raw := range asList(doc["fields"]) {
					field, _ := asMap(raw)
					fieldID := stringValue(field["id"])
					enumID := strings.TrimPrefix(stringValue(field["type"]), "*")
					if fieldID == "" || !strings.HasPrefix(enumID, "data.enums.") {
						continue
					}
					enumSubjects[enumID] = append(enumSubjects[enumID], lifecycleSubjectValue{
						ID:     contractspec.LowerCamel(short + "_" + contractspec.SnakeCase(fieldID)),
						Entity: entityID,
						Field:  fieldID,
					})
				}
			}
		}
		for file := range a.LifecycleFiles {
			doc, err := loadYAML(filepath.Join(root, file))
			if err != nil {
				return nil, err
			}
			enumID := stringValue(doc["enum"])
			if enumID != "" {
				a.LifecycleStates[file] = enumValues[enumID]
			}
			subs := enumSubjects[enumID]
			sort.SliceStable(subs, func(i, j int) bool {
				if subs[i].Entity == subs[j].Entity {
					return false
				}
				return subs[i].Entity < subs[j].Entity
			})
			a.LifecycleSubjects[file] = subs
		}
	}
	for id := range a.FlowRuleUsedBy {
		a.FlowRuleUsedBy[id] = uniqueSorted(a.FlowRuleUsedBy[id])
	}
	for id := range a.ServiceRuleUsedBy {
		a.ServiceRuleUsedBy[id] = uniqueSorted(a.ServiceRuleUsedBy[id])
	}
	for id := range a.HTTPOperationUsedBy {
		a.HTTPOperationUsedBy[id] = uniqueSorted(a.HTTPOperationUsedBy[id])
	}
	for id := range a.FlowOperationUsedBy {
		a.FlowOperationUsedBy[id] = uniqueSorted(a.FlowOperationUsedBy[id])
	}
	for id := range a.ErrorUsedBy {
		a.ErrorUsedBy[id] = mergeRefs(a.ErrorUsedBy[id])
	}
	return a, nil
}

// parseStepLifecycleRefs 读取 step.lifecycles 的 lifecycle ID 列表。
func parseStepLifecycleRefs(raw any) []string {
	out := []string{}
	for _, item := range asList(raw) {
		if ref, ok := item.(string); ok && ref != "" {
			out = append(out, ref)
		}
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

// mergeRefs 汇总同 id 的引用次数并按 id 排序。
func mergeRefs(refs []i18nusage.Ref) []i18nusage.Ref {
	counts := map[string]int{}
	for _, ref := range refs {
		if ref.ID != "" {
			counts[ref.ID] += ref.Count
		}
	}
	out := make([]i18nusage.Ref, 0, len(counts))
	for id, count := range counts {
		out = append(out, i18nusage.Ref{ID: id, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// refsFromRaw 读取 used_by 的 { id, count } 列表。
func refsFromRaw(raw any) []i18nusage.Ref {
	out := []i18nusage.Ref{}
	for _, item := range asList(raw) {
		m, _ := asMap(item)
		id, _ := m["id"].(string)
		count := 0
		switch n := m["count"].(type) {
		case int:
			count = n
		case int64:
			count = int(n)
		case float64:
			count = int(n)
		}
		if id != "" {
			out = append(out, i18nusage.Ref{ID: id, Count: count})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func sameRefs(a, b []i18nusage.Ref) bool {
	if len(a) != len(b) {
		return false
	}
	as := append([]i18nusage.Ref{}, a...)
	bs := append([]i18nusage.Ref{}, b...)
	sort.Slice(as, func(i, j int) bool { return as[i].ID < as[j].ID })
	sort.Slice(bs, func(i, j int) bool { return bs[i].ID < bs[j].ID })
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}

// renderUseRefs 渲染 errors[].used_by 的 { id, count } flow 列表。
func renderUseRefs(refs []i18nusage.Ref) string {
	if len(refs) == 0 {
		return "[ ]"
	}
	parts := make([]string, 0, len(refs))
	for _, ref := range refs {
		parts = append(parts, fmt.Sprintf("{ id: %s, count: %d }", yamlScalar(ref.ID), ref.Count))
	}
	return "[ " + strings.Join(parts, ", ") + " ]"
}

// refsFromFiles 把协议文件列表转成 used_by 引用。
func refsFromFiles(files []string) []i18nusage.Ref {
	out := make([]i18nusage.Ref, 0, len(files))
	for _, file := range files {
		out = append(out, i18nusage.Ref{ID: file, Count: 1})
	}
	return out
}

// renderUseRefsBlock 渲染 errors[].used_by 的 block 列表。
func renderUseRefsBlock(refs []i18nusage.Ref) []string {
	if len(refs) == 0 {
		return []string{"    used_by: [ ]"}
	}
	out := []string{"    used_by:"}
	for _, ref := range refs {
		out = append(out, fmt.Sprintf("      - { id: %s, count: %d }", ref.ID, ref.Count))
	}
	return out
}

// syncErrorUsedBy 把 used_by 写回 errors[] 的条目，兼容 flow 与 block 两种写法。
func syncErrorUsedBy(path, itemValue string, refs []i18nusage.Ref) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	listStart := -1
	for i, line := range lines {
		if line == "errors:" {
			listStart = i
			break
		}
	}
	if listStart < 0 {
		return false, fmt.Errorf("%s: list errors not found", path)
	}
	for i := listStart + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "  - id: ") {
			itemID := strings.TrimSpace(strings.TrimPrefix(lines[i], "  - id:"))
			if itemID != itemValue {
				continue
			}
			end := i + 1
			for end < len(lines) && (strings.HasPrefix(lines[end], "    ") || strings.TrimSpace(lines[end]) == "") {
				end++
			}
			usedAt := -1
			for j := i + 1; j < end; j++ {
				if strings.HasPrefix(lines[j], "    used_by:") {
					usedAt = j
					break
				}
			}
			block := renderUseRefsBlock(refs)
			if usedAt >= 0 {
				valueEnd := usedAt + 1
				for valueEnd < end && strings.HasPrefix(lines[valueEnd], "      ") {
					valueEnd++
				}
				next := append([]string{}, lines[:usedAt]...)
				next = append(next, block...)
				next = append(next, lines[valueEnd:]...)
				if strings.Join(next, "\n") == strings.Join(lines, "\n") {
					return false, nil
				}
				lines = next
			} else {
				insertAt := end
				for insertAt > i+1 && strings.TrimSpace(lines[insertAt-1]) == "" {
					insertAt--
				}
				next := append([]string{}, lines[:insertAt]...)
				next = append(next, block...)
				next = append(next, lines[insertAt:]...)
				lines = next
			}
			return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
		}
		if !isFlowItemStart(lines[i]) {
			if strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(lines[i], " ") {
				break
			}
			continue
		}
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
		newText, matched, err := syncFlowRaw(joined, "id", itemValue, "used_by", renderUseRefs(refs))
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
	}
	return false, fmt.Errorf("%s: item id=%s not found", path, itemValue)
}

// Write 把锚点写回 rules/states/queues 文件。
func (a *Anchors) Write(root string) ([]string, error) {
	var changed []string
	for _, file := range sortedStringKeys(a.RuleFiles) {
		stem := strings.TrimSuffix(filepath.Base(file), ".yaml")
		for _, id := range a.RuleFiles[file] {
			full := contractid.FlowRuleID(stem, id)
			ok, err := syncItemFieldBlock(filepath.Join(root, file), "rules", "id", id, "used_by", a.FlowRuleUsedBy[full])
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
			ok, err := syncItemFieldBlock(filepath.Join(root, file), "operations", "id", id, "used_by", a.FlowOperationUsedBy[full])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedStringKeys(a.ErrorFiles) {
		for _, full := range a.ErrorFiles[file] {
			id := full[strings.LastIndex(full, ".")+1:]
			ok, err := syncErrorUsedBy(filepath.Join(root, file), id, a.ErrorUsedBy[full])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedLifecycleFileKeys(a.LifecycleFiles) {
		if values, ok := a.LifecycleStates[file]; ok {
			ok, err := syncNestedFieldFlow(filepath.Join(root, file), "states", "values", values)
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
		if subjects, ok := a.LifecycleSubjects[file]; ok {
			ok, err := syncTopLevelFieldLines(filepath.Join(root, file), "subjects", renderLifecycleSubjectLines(subjects))
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
		for _, item := range a.LifecycleFiles[file] {
			if item.kind == "gate" {
				ok, err := syncItemFieldBlock(filepath.Join(root, file), "gates", "id", item.name, "implemented_by", a.LifecycleGates[item.id])
				if err != nil {
					return changed, err
				}
				if ok {
					changed = append(changed, file)
				}
				continue
			}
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
	for _, file := range sortedStringKeys(a.QueueFiles) {
		for _, id := range a.QueueFiles[file] {
			full := contractid.QueueID(id)
			ok, err := syncItemField(filepath.Join(root, file), "queues", "id", id, "emitted_by", a.Messages[full])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedStringKeys(a.CronFiles) {
		for _, id := range a.CronFiles[file] {
			full := contractid.CronID(id)
			ok, err := syncItemField(filepath.Join(root, file), "crons", "id", id, "start_by", a.cronStartValues(full))
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
			ok, err = syncItemField(filepath.Join(root, file), "crons", "id", id, "stop_by", a.CronStops[full])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedStringKeys(a.MountServices) {
		ok, err := syncNestedField(filepath.Join(root, file), "mount", "services", a.MountServices[file])
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	for _, file := range sortedStringKeys(a.MountFlows) {
		ok, err := syncNestedField(filepath.Join(root, file), "mount", "flows", a.MountFlows[file])
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	for _, anchor := range a.HTTPOperations {
		ok, err := syncHTTPOperationUsedBy(filepath.Join(root, anchor.File), anchor, a.HTTPOperationUsedBy[anchor.ID])
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, anchor.File)
		}
	}
	for _, file := range sortedMountKeys(a.ServiceMounts) {
		ok, err := syncServiceMount(filepath.Join(root, file), a.ServiceMounts[file], a.MountProtocols)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	if serviceTarget, err := resolveTarget(root, "cap.services"); err == nil {
		for _, f := range glob(root, filepath.Join(serviceTarget.dir, serviceTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return changed, err
			}
			relFile := rel(root, f)
			fileID, _ := doc["id"].(string)
			for _, raw := range asList(doc["rules"]) {
				rule, _ := asMap(raw)
				ruleID, _ := rule["id"].(string)
				if ruleID == "" {
					continue
				}
				ok, err := syncItemFieldBlock(filepath.Join(root, relFile), "rules", "id", ruleID, "used_by", a.ServiceRuleUsedBy[fileID+".rules."+ruleID])
				if err != nil {
					return changed, err
				}
				if ok {
					changed = append(changed, relFile)
				}
			}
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
				if a.StepClosure == nil {
					continue
				}
				for _, rawStep := range asList(item["steps"]) {
					step, _ := asMap(rawStep)
					stepID, _ := step["id"].(string)
					if stepID == "" {
						continue
					}
					ok, err = syncStepObjectList(filepath.Join(root, relFile), name, stepID, "errors", renderErrors(a.StepClosure.MergedErrors(contractid.ServiceID(fileID, name), stepID)))
					if err != nil {
						return changed, err
					}
					if ok {
						changed = append(changed, relFile)
					}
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
		for _, raw := range asList(doc["errors"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			module := errorFileModule(file)
			full := contractid.ErrorID(module, id)
			rawUsed, usedPresent := item["used_by"]
			got := refsFromRaw(rawUsed)
			if !usedPresent || !sameRefs(got, a.ErrorUsedBy[full]) {
				drift = append(drift, fmt.Sprintf("%s: %s.used_by must be %v, got %v", file, id, a.ErrorUsedBy[full], got))
			}
		}
	}
	for _, file := range sortedLifecycleFileKeys(a.LifecycleFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		if want, ok := a.LifecycleStates[file]; ok {
			states, _ := asMap(doc["states"])
			if got := stringList(states["values"]); !sameOrderedStrings(got, want) {
				drift = append(drift, fmt.Sprintf("%s: states.values must be %v, got %v", file, want, got))
			}
		}
		if want, ok := a.LifecycleSubjects[file]; ok {
			got := lifecycleSubjectsFromDoc(doc["subjects"])
			if !sameLifecycleSubjectValues(got, want) {
				drift = append(drift, fmt.Sprintf("%s: subjects must be generated from data.entities lifecycle fields: want %v, got %v", file, want, got))
			}
		}
		fileID, _ := doc["id"].(string)
		for _, item := range a.LifecycleFiles[file] {
			if item.kind == "gate" {
				for _, raw := range asList(doc["gates"]) {
					gate, _ := asMap(raw)
					name, _ := gate["id"].(string)
					if fileID+".gates."+name != item.id {
						continue
					}
					got := stringList(gate["implemented_by"])
					if !sameSet(got, a.LifecycleGates[item.id]) {
						drift = append(drift, fmt.Sprintf("%s: %s.implemented_by must be %v, got %v", file, item.id, a.LifecycleGates[item.id], got))
					}
				}
				continue
			}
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
	}
	for _, file := range sortedStringKeys(a.QueueFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		for _, raw := range asList(doc["queues"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			got := stringList(item["emitted_by"])
			full := contractid.QueueID(id)
			if !sameSet(got, a.Messages[full]) {
				drift = append(drift, fmt.Sprintf("%s: %s.emitted_by must be %v, got %v", file, id, a.Messages[full], got))
			}
		}
	}
	for _, file := range sortedStringKeys(a.CronFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		for _, raw := range asList(doc["crons"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			full := contractid.CronID(id)
			wantStarts := a.cronStartValues(full)
			if got := stringList(item["start_by"]); !sameSet(got, wantStarts) {
				drift = append(drift, fmt.Sprintf("%s: %s.start_by must be %v, got %v", file, id, wantStarts, got))
			}
			if got := stringList(item["stop_by"]); !sameSet(got, a.CronStops[full]) {
				drift = append(drift, fmt.Sprintf("%s: %s.stop_by must be %v, got %v", file, id, a.CronStops[full], got))
			}
		}
	}
	for _, file := range sortedStringKeys(a.MountServices) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		mount, _ := asMap(doc["mount"])
		got := []string{}
		if mount != nil {
			got = stringList(mount["services"])
		}
		if !sameSet(got, a.MountServices[file]) {
			drift = append(drift, fmt.Sprintf("%s: mount.services must be %v, got %v", file, a.MountServices[file], got))
		}
	}
	for _, file := range sortedStringKeys(a.MountFlows) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		mount, _ := asMap(doc["mount"])
		got := []string{}
		if mount != nil {
			got = stringList(mount["flows"])
		}
		if !sameSet(got, a.MountFlows[file]) {
			drift = append(drift, fmt.Sprintf("%s: mount.flows must be %v, got %v", file, a.MountFlows[file], got))
		}
	}
	for _, anchor := range a.HTTPOperations {
		doc, err := loadYAML(filepath.Join(root, anchor.File))
		if err != nil {
			return nil, err
		}
		op := httpOperationFromDoc(doc, anchor)
		got := []string{}
		if op != nil {
			got = stringList(op["used_by"])
		}
		want := a.HTTPOperationUsedBy[anchor.ID]
		if !sameSet(got, want) {
			drift = append(drift, fmt.Sprintf("%s: %s.used_by must be %v, got %v", anchor.File, anchor.ID, want, got))
		}
	}
	for _, file := range sortedMountKeys(a.ServiceMounts) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		mount, _ := asMap(doc["mount"])
		got := serviceplan.Mount{}
		gotHandlers := []string{}
		if mount != nil {
			for _, raw := range asList(mount["handlers"]) {
				item, _ := asMap(raw)
				gotHandlers = append(gotHandlers, stringValue(item["service"])+"\x00"+stringValue(item["protocol"]))
			}
			got.Publics = stringList(mount["publics"])
			got.Internals = stringList(mount["internals"])
			got.Crons = stringList(mount["crons"])
			got.Queues = stringList(mount["queues"])
			for _, rawChain := range asList(mount["transactions"]) {
				got.Transactions = append(got.Transactions, stringList(rawChain))
			}
		}
		want := a.ServiceMounts[file]
		wantHandlers := []string{}
		for _, handler := range want.Handlers {
			wantHandlers = append(wantHandlers, handler+"\x00"+a.MountProtocols[handler])
		}
		if !sameSet(gotHandlers, wantHandlers) {
			drift = append(drift, fmt.Sprintf("%s: mount.handlers must be %v, got %v", file, wantHandlers, gotHandlers))
		}
		for _, item := range []struct {
			field string
			got   []string
			want  []string
		}{
			{"publics", got.Publics, want.Publics},
			{"internals", got.Internals, want.Internals},
			{"crons", got.Crons, want.Crons},
			{"queues", got.Queues, want.Queues},
		} {
			if !sameSet(item.got, item.want) {
				drift = append(drift, fmt.Sprintf("%s: mount.%s must be %v, got %v", file, item.field, item.want, item.got))
			}
		}
		if !sameStringChains(got.Transactions, want.Transactions) {
			drift = append(drift, fmt.Sprintf("%s: mount.transactions must be %v, got %v", file, want.Transactions, got.Transactions))
		}
	}
	if serviceTarget, err := resolveTarget(root, "cap.services"); err == nil {
		for _, f := range glob(root, filepath.Join(serviceTarget.dir, serviceTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			relFile := rel(root, f)
			fileID, _ := doc["id"].(string)
			for _, raw := range asList(doc["rules"]) {
				rule, _ := asMap(raw)
				ruleID, _ := rule["id"].(string)
				if ruleID == "" {
					continue
				}
				got := stringList(rule["used_by"])
				want := a.ServiceRuleUsedBy[fileID+".rules."+ruleID]
				if !sameSet(got, want) {
					drift = append(drift, fmt.Sprintf("%s: %s.used_by must be %v, got %v", relFile, fileID+".rules."+ruleID, want, got))
				}
			}
			for _, raw := range asList(doc["services"]) {
				item, _ := asMap(raw)
				name, _ := item["id"].(string)
				if name == "" {
					continue
				}
				got := stringList(item["used_by"])
				serviceID := contractid.ServiceID(fileID, name)
				want := a.ServiceUsedBy[serviceID]
				if !sameSet(got, want) {
					drift = append(drift, fmt.Sprintf("%s: %s.used_by must be %v, got %v", relFile, fileID+"."+name, want, got))
				}
				if a.StepClosure == nil {
					continue
				}
				for _, rawStep := range asList(item["steps"]) {
					step, _ := asMap(rawStep)
					stepID, _ := step["id"].(string)
					if stepID == "" {
						continue
					}
					if got, want := errorLines(step["errors"]), renderErrors(a.StepClosure.MergedErrors(serviceID, stepID)); !sameLines(got, want) {
						drift = append(drift, fmt.Sprintf("%s: %s.steps.%s.errors must be %v, got %v", relFile, serviceID, stepID, want, got))
					}
				}
			}
		}
	}
	return drift, nil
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

// syncNestedField 在 top-level objectKey 块内设置字段（块风格列表）。
func syncNestedField(path, objectKey, field string, values []string) (bool, error) {
	rendered := []string{"  " + field + ":"}
	if len(values) == 0 {
		rendered = []string{"  " + field + ": [ ]"}
	} else {
		for _, value := range values {
			rendered = append(rendered, "    - "+value)
		}
	}
	return syncNestedFieldLines(path, objectKey, field, rendered)
}

// syncNestedFieldFlow 在 top-level objectKey 块内设置字段（单行 flow 列表，如 [ a, b ]）。
func syncNestedFieldFlow(path, objectKey, field string, values []string) (bool, error) {
	return syncNestedFieldLines(path, objectKey, field, []string{"  " + field + ": " + renderFlowList(values)})
}

func syncNestedFieldLines(path, objectKey, field string, rendered []string) (bool, error) {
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
	for i := objStart + 1; i < end; i++ {
		trim := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trim, field+":") {
			j := fieldBlockEnd(lines, i+1, end, 2)
			if sameLines(lines[i:j], rendered) {
				return false, nil
			}
			lines = append(lines[:i], append(rendered, lines[j:]...)...)
			return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
		}
	}
	insert := end
	for insert > objStart+1 && strings.TrimSpace(lines[insert-1]) == "" {
		insert--
	}
	lines = append(lines[:insert], append(rendered, lines[insert:]...)...)
	return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// syncItemField 在 listKey 列表中找到 itemKey=itemValue 的块，
// 用块风格替换或插入 field 行。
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
	rendered := []string{"    " + field + ": [ ]"}
	if len(values) > 0 {
		rendered = []string{"    " + field + ":"}
		for _, value := range values {
			rendered = append(rendered, "      - "+yamlBlockScalar(value))
		}
	}
	if fieldLine >= 0 {
		j := fieldBlockEnd(lines, fieldLine+1, itemEnd, 4)
		if sameLines(lines[fieldLine:j], rendered) {
			return false, nil
		}
		lines = append(lines[:fieldLine], append(rendered, lines[j:]...)...)
	} else {
		anchor := "summary:"
		switch field {
		case "used_by", "implemented_by":
			anchor = ""
		case "consumed_by", "consumers":
			anchor = "emitted_by:"
		case "emitted_by", "start_by":
			anchor = "service:"
			if listKey == "queues" {
				anchor = "payload:"
			}
		case "stop_by":
			anchor = "start_by:"
		}
		insert := itemEnd
		if anchor != "" {
			for i := itemStart + 1; i < itemEnd; i++ {
				if strings.HasPrefix(lines[i], "    "+anchor) {
					insert = i + 1
					if anchor == "start_by:" || anchor == "payload:" {
						insert = fieldBlockEnd(lines, insert, itemEnd, 4)
					}
					break
				}
			}
		}
		if insert == itemEnd {
			for insert > itemStart+1 && strings.TrimSpace(lines[insert-1]) == "" {
				insert--
			}
		}
		lines = append(lines[:insert], append(rendered, lines[insert:]...)...)
	}
	out := strings.Join(lines, "\n") + "\n"
	if out == string(b) {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(out), 0o644)
}

// syncItemFieldBlock 在 listKey 列表中找到 itemKey=itemValue 的块，
// 以块风格替换或插入字段（每项一行），用于 used_by / implemented_by。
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
		rendered = []string{"    " + field + ": [ ]"}
	} else {
		for _, value := range values {
			rendered = append(rendered, "      - "+yamlBlockScalar(value))
		}
	}
	fieldLine := -1
	for i := itemStart + 1; i < itemEnd; i++ {
		if strings.HasPrefix(lines[i], "    "+field+":") {
			fieldLine = i
			break
		}
	}
	if fieldLine >= 0 {
		j := fieldBlockEnd(lines, fieldLine+1, itemEnd, 4)
		if sameLines(lines[fieldLine:j], rendered) {
			return false, nil
		}
		lines = append(lines[:fieldLine], append(rendered, lines[j:]...)...)
	} else {
		insert := itemEnd
		for insert > itemStart+1 && strings.TrimSpace(lines[insert-1]) == "" {
			insert--
		}
		lines = append(lines[:insert], append(rendered, lines[insert:]...)...)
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
	return syncFlowRaw(text, itemKey, itemValue, field, renderFlowList(values))
}

// syncFlowRaw 把 flow mapping 项中的 field 替换为已渲染的值；其他内容保持原样。
func syncFlowRaw(text, itemKey, itemValue, field, rendered string) (string, bool, error) {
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

// flowClose 返回与 open 处 { 匹配的 } 下标；复用统一 flow 集合扫描器。
func flowClose(s string, open int) int {
	if open < 0 || open >= len(s) || s[open] != '{' {
		return -1
	}
	close := flowCollectionClose(s, open)
	if close < 0 || s[close] != '}' {
		return -1
	}
	return close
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

func fieldBlockEnd(lines []string, start, end, fieldIndent int) int {
	// 字段值若是跨行 flow 集合，其闭合行可能缩进到与字段同级甚至更低，
	// 不能按块缩进规则截断，否则会遗留悬空的闭合括号。
	if start > 0 && start <= len(lines) {
		if open := flowValueStart(lines[start-1]); open >= 0 {
			joined := strings.Join(lines[start-1:end], "\n")
			if close := flowCollectionClose(joined, open); close >= 0 {
				return start + strings.Count(joined[:close+1], "\n")
			}
		}
	}
	j := start
	for j < end {
		if strings.TrimSpace(lines[j]) == "" {
			k := j
			for k < end && strings.TrimSpace(lines[k]) == "" {
				k++
			}
			if k < end && lineIndent(lines[k]) > fieldIndent {
				j = k
				continue
			}
			break
		}
		if lineIndent(lines[j]) <= fieldIndent {
			break
		}
		j++
	}
	return j
}

func flowValueStart(line string) int {
	colon := strings.Index(line, ":")
	if colon < 0 {
		return -1
	}
	for i := colon + 1; i < len(line); i++ {
		switch line[i] {
		case ' ', '\t':
			continue
		case '[', '{':
			return i
		default:
			return -1
		}
	}
	return -1
}

func flowCollectionClose(s string, open int) int {
	var stack []byte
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
		case '[', '{':
			stack = append(stack, c)
		case ']', '}':
			if len(stack) == 0 {
				return -1
			}
			want := byte(']')
			if stack[len(stack)-1] == '{' {
				want = '}'
			}
			if c != want {
				return -1
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return i
			}
		}
	}
	return -1
}

func lineIndent(s string) int {
	return len(s) - len(strings.TrimLeft(s, " "))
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
		return "[ ]"
	}
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, yamlScalar(value))
	}
	return "[ " + strings.Join(quoted, ", ") + " ]"
}

// yamlBlockScalar 为块序列项选择标量写法：路径中的 {} 在块上下文中安全，保持不引用以减少 diff。
func yamlBlockScalar(value string) string {
	if value == "" || strings.ContainsAny(value, "\n\r") || strings.Contains(value, " #") {
		return strconv.Quote(value)
	}
	switch value[0] {
	case '-', '?', ':', ',', '[', ']', '{', '}', '#', '&', '*', '!', '|', '>', '\'', '"', '%', '@', '`':
		return strconv.Quote(value)
	}
	return value
}

// yamlScalar 对含 YAML flow 指示符的值加双引号，避免 {id} 等路径破坏 flow mapping。
func yamlScalar(value string) string {
	if value == "" {
		return `""`
	}
	if strings.ContainsAny(value, "{}[],:#&*?|-<>=!%@`\"' \t") {
		return strconv.Quote(value)
	}
	return value
}

// pageErrorUsedBy 返回错误 → 引用它的页面契约文件与次数。
func pageErrorUsedBy(root string) map[string]map[string]int {
	dir, pattern := "contracts/features/pages", "*.yaml"
	if target, err := resolveTarget(root, "feature.pages"); err == nil {
		dir, pattern = target.dir, target.glob
	}
	out := map[string]map[string]int{}
	for _, file := range glob(root, filepath.Join(dir, pattern)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		pageID, _ := doc["id"].(string)
		if pageID == "" {
			continue
		}
		actions, _ := asMap(doc["actions"])
		for _, rawAction := range actions {
			action, _ := asMap(rawAction)
			for _, rawStep := range asList(action["steps"]) {
				step, _ := asMap(rawStep)
				for _, rawErr := range asList(step["errors"]) {
					entry, _ := asMap(rawErr)
					code := stringValue(entry["error"])
					if code == "" {
						continue
					}
					if out[code] == nil {
						out[code] = map[string]int{}
					}
					out[code][pageID]++
				}
			}
		}
	}
	return out
}

// errorCodeSet 返回 response 中登记了 code/status 的 wire 错误。
func errorCodeSet(root string) map[string]bool {
	out := map[string]bool{}
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/response.yaml"))
	if err != nil {
		return out
	}
	errors, _ := asMap(doc["errors"])
	for full := range errors {
		out[full] = true
	}
	return out
}

func refsFromCountMap(counts map[string]int) []i18nusage.Ref {
	out := make([]i18nusage.Ref, 0, len(counts))
	for id, count := range counts {
		out = append(out, i18nusage.Ref{ID: id, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// pageOperationConsumers 返回 flow operation → 引用它的页面 action step 集合。
// 页面目录优先取 feature.pages targets；测试夹具没有 _meta 时回退到规范路径。
func pageOperationConsumers(root string) map[string][]string {
	out := map[string][]string{}
	var files []string
	if targets, err := featureTargets(root); err == nil {
		for _, target := range targets {
			files = append(files, glob(root, filepath.Join(target.dir, target.glob))...)
		}
	} else {
		files = glob(root, "contracts/features/pages/*.yaml")
	}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		pageID, _ := doc["id"].(string)
		if pageID == "" {
			continue
		}
		actions, _ := asMap(doc["actions"])
		for actionName, raw := range actions {
			action, _ := asMap(raw)
			for _, rawStep := range asList(action["steps"]) {
				step, _ := asMap(rawStep)
				if stringValue(step["kind"]) != "operations" {
					continue
				}
				operation := stringValue(step["operation"])
				stepID := stringValue(step["id"])
				if operation == "" || stepID == "" {
					continue
				}
				ref := pageID + ".actions." + actionName + ".steps." + stepID
				if !contains(out[operation], ref) {
					out[operation] = append(out[operation], ref)
				}
			}
		}
	}
	// Cross-flow operation calls are operation consumers too (used_by includes both
	// container action steps and caller flow operation steps).
	if flowTarget, err := resolveTarget(root, "feature.flows"); err == nil {
		for _, file := range glob(root, filepath.Join(flowTarget.dir, flowTarget.glob)) {
			doc, err := loadYAML(file)
			if err != nil {
				continue
			}
			flowID, _ := doc["id"].(string)
			for _, rawOp := range asList(doc["operations"]) {
				op, _ := asMap(rawOp)
				opID := stringValue(op["id"])
				if flowID == "" || opID == "" {
					continue
				}
				for _, rawStep := range asList(op["steps"]) {
					step, _ := asMap(rawStep)
					target := stringValue(step["operation"])
					stepID := stringValue(step["id"])
					if target == "" || stepID == "" {
						continue
					}
					ref := flowID + ".operations." + opID + ".steps." + stepID
					if !contains(out[target], ref) {
						out[target] = append(out[target], ref)
					}
				}
			}
		}
	}
	return out
}

// renderLifecycleSubjectLines 渲染生命周期 subjects 块（由 data.entities 字段生成）。
func renderLifecycleSubjectLines(subjects []lifecycleSubjectValue) []string {
	lines := []string{"subjects:"}
	for _, subj := range subjects {
		lines = append(lines, fmt.Sprintf("  - { id: %s, entity: %s, field: %s }", subj.ID, subj.Entity, subj.Field))
	}
	return lines
}

func lifecycleSubjectsFromDoc(raw any) []lifecycleSubjectValue {
	var out []lifecycleSubjectValue
	for _, item := range asList(raw) {
		m, _ := asMap(item)
		out = append(out, lifecycleSubjectValue{ID: stringValue(m["id"]), Entity: stringValue(m["entity"]), Field: stringValue(m["field"])})
	}
	return out
}

func sameLifecycleSubjectValues(a, b []lifecycleSubjectValue) bool {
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

func sameOrderedStrings(a, b []string) bool {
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

func httpOperationFromDoc(doc map[string]any, anchor httpOperationAnchor) map[string]any {
	paths, _ := asMap(doc["paths"])
	rawClient, _ := asMap(paths[anchor.Client])
	rawVersion, _ := asMap(rawClient[anchor.Version])
	rawBusiness, _ := asMap(rawVersion[anchor.Business])
	op, _ := asMap(rawBusiness[anchor.Method])
	return op
}

// syncTopLevelFieldLines 替换顶层字段（如 subjects）的完整块。
func syncTopLevelFieldLines(path, field string, rendered []string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, field+":") {
			start = i
			break
		}
	}
	if start < 0 {
		if len(lines) > 0 && lines[len(lines)-1] != "" {
			lines = append(lines, "")
		}
		lines = append(lines, rendered...)
	} else {
		end := fieldBlockEnd(lines, start+1, len(lines), 0)
		lines = append(lines[:start], append(rendered, lines[end:]...)...)
	}
	out := strings.Join(lines, "\n") + "\n"
	if out == string(b) {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(out), 0o644)
}

// syncHTTPOperationUsedBy 写回 paths.<client>.<version>.<business>.<method>.used_by。
func syncHTTPOperationUsedBy(path string, anchor httpOperationAnchor, values []string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	findChild := func(start, end, indent int, key string) int {
		prefix := strings.Repeat(" ", indent) + key + ":"
		for i := start; i < end; i++ {
			if lines[i] == prefix || strings.HasPrefix(lines[i], prefix+" ") {
				return i
			}
		}
		return -1
	}
	blockEnd := func(start, indent int) int {
		j := start
		for j < len(lines) {
			if strings.TrimSpace(lines[j]) != "" && lineIndent(lines[j]) <= indent {
				break
			}
			j++
		}
		return j
	}
	pathsLine := -1
	for i, line := range lines {
		if line == "paths:" {
			pathsLine = i
			break
		}
	}
	if pathsLine < 0 {
		return false, fmt.Errorf("%s: paths not found", path)
	}
	pathsEnd := blockEnd(pathsLine+1, 0)
	clientLine := findChild(pathsLine+1, pathsEnd, 2, anchor.Client)
	if clientLine < 0 {
		return false, fmt.Errorf("%s: path client %s not found", path, anchor.Client)
	}
	versionLine := findChild(clientLine+1, blockEnd(clientLine+1, 2), 4, anchor.Version)
	if versionLine < 0 {
		return false, fmt.Errorf("%s: path version %s not found", path, anchor.Version)
	}
	businessLine := findChild(versionLine+1, blockEnd(versionLine+1, 4), 6, anchor.Business)
	if businessLine < 0 {
		return false, fmt.Errorf("%s: path business %s not found", path, anchor.Business)
	}
	methodLine := findChild(businessLine+1, blockEnd(businessLine+1, 6), 8, anchor.Method)
	if methodLine < 0 {
		return false, fmt.Errorf("%s: path method %s not found", path, anchor.Method)
	}
	opEnd := blockEnd(methodLine+1, 8)
	rendered := renderListBlock("          ", "used_by", values)
	fieldLine := findChild(methodLine+1, opEnd, 10, "used_by")
	if fieldLine < 0 {
		insert := opEnd
		for insert > methodLine+1 && strings.TrimSpace(lines[insert-1]) == "" {
			insert--
		}
		lines = append(lines[:insert], append(rendered, lines[insert:]...)...)
	} else {
		fieldEnd := fieldBlockEnd(lines, fieldLine+1, opEnd, 10)
		if sameLines(lines[fieldLine:fieldEnd], rendered) {
			return false, nil
		}
		lines = append(lines[:fieldLine], append(rendered, lines[fieldEnd:]...)...)
	}
	out := strings.Join(lines, "\n") + "\n"
	if out == string(b) {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(out), 0o644)
}
