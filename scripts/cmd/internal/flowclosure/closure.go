// Package flowclosure 把 feature.flows 的 kind 展开为完整调用闭包。
//
// 只生成、不反写：源仍是 flows / pages / HTTP / services / queries。
package flowclosure

import (
	"fmt"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type Doc struct {
	SchemaVersion int    `yaml:"schema_version"`
	GeneratedFrom string `yaml:"generated_from"`
	Flows         []Flow `yaml:"flows"`
}

type Flow struct {
	ID         string      `yaml:"id"`
	Summary    string      `yaml:"summary"`
	Pipelines  []Pipeline  `yaml:"pipelines"`
	Operations []Operation `yaml:"operations"`
}

type Pipeline struct {
	ID      string   `yaml:"id"`
	Summary string   `yaml:"summary"`
	Path    []string `yaml:"path"`
}

type Operation struct {
	ID       string    `yaml:"id"`
	Summary  string    `yaml:"summary"`
	Triggers []Trigger `yaml:"triggers,omitempty"`
	APIs     []API     `yaml:"apis"`
	Services []Service `yaml:"services"`
	Rules    []Rule    `yaml:"rules,omitempty"`
}

type Trigger struct {
	Page    string    `yaml:"page"`
	Action  string    `yaml:"action"`
	Calls   []Call    `yaml:"calls"`
	Effects []Effect  `yaml:"effects,omitempty"`
	OnError []ErrorUI `yaml:"on_error,omitempty"`
}

type Call struct {
	Capability string  `yaml:"capability"`
	Operation  string  `yaml:"operation"`
	Params     []Param `yaml:"params,omitempty"`
}

type Param struct {
	Name     string `yaml:"name"`
	From     string `yaml:"from"`
	Required bool   `yaml:"required,omitempty"`
	Optional bool   `yaml:"optional,omitempty"`
	Type     string `yaml:"type,omitempty"`
}

type Effect struct {
	Effect  string   `yaml:"effect"`
	Route   string   `yaml:"route,omitempty"`
	Widget  string   `yaml:"widget,omitempty"`
	Sources []string `yaml:"sources,omitempty"`
}

type ErrorUI struct {
	Error string `yaml:"error"`
	UI    string `yaml:"ui"`
}

type API struct {
	ID      string `yaml:"id"`
	Method  string `yaml:"method"`
	Path    string `yaml:"path"`
	Service string `yaml:"service"`
}

type Service struct {
	ID         string   `yaml:"id"`
	Calls      []string `yaml:"calls,omitempty"`
	Rules      []string `yaml:"rules,omitempty"`
	Queries    []Query  `yaml:"queries,omitempty"`
	Events     []string `yaml:"events,omitempty"`
	Lifecycles []string `yaml:"lifecycles,omitempty"`
	Errors     []string `yaml:"errors,omitempty"`
}

type Query struct {
	ID     string   `yaml:"id"`
	Tables []string `yaml:"tables,omitempty"`
	Writes []string `yaml:"writes,omitempty"`
}

type Rule struct {
	ID            string   `yaml:"id"`
	Kind          string   `yaml:"kind"`
	Layers        []string `yaml:"layers,omitempty"`
	Summary       string   `yaml:"summary"`
	Errors        []string `yaml:"errors,omitempty"`
	ImplementedBy []string `yaml:"implemented_by"`
}

// mergeFlowList 合并并去重两个字符串列表，保留排序稳定性。
func mergeFlowList(a, b []string) []string {
	set := map[string]bool{}
	for _, item := range a {
		set[item] = true
	}
	for _, item := range b {
		set[item] = true
	}
	out := make([]string, 0, len(set))
	for item := range set {
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

type index struct {
	pages    map[string]map[string]any
	httpOps  map[string]API
	services map[string]map[string]any
	queries  map[string]Query
}

func Build(root string) (*Doc, error) {
	idx, err := loadIndex(root)
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(root, "contracts/features/flows/*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	doc := &Doc{SchemaVersion: 1, GeneratedFrom: "contracts/features/flows"}
	for _, file := range files {
		flowDoc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		contractid.NormalizeFlowRules(flowDoc, strings.TrimSuffix(filepath.Base(file), ".yaml"))
		flowID := stringValue(flowDoc["id"])
		if flowID == "" {
			continue
		}
		flow := Flow{ID: flowID, Summary: stringValue(flowDoc["summary"])}
		for _, raw := range asList(flowDoc["pipelines"]) {
			item := asMap(raw)
			if id := stringValue(item["id"]); id != "" {
				flow.Pipelines = append(flow.Pipelines, Pipeline{ID: id, Summary: stringValue(item["summary"]), Path: stringList(item["path"])})
			}
		}
		rules := map[string]map[string]any{}
		for _, raw := range asList(flowDoc["rules"]) {
			item := asMap(raw)
			if id := stringValue(item["id"]); id != "" {
				rules[id] = item
			}
		}
		pageIDs := make([]string, 0, len(idx.pages))
		for pageID := range idx.pages {
			pageIDs = append(pageIDs, pageID)
		}
		sort.Strings(pageIDs)
		for _, raw := range asList(flowDoc["operations"]) {
			kindDoc := asMap(raw)
			kind := Operation{ID: stringValue(kindDoc["id"]), Summary: stringValue(kindDoc["summary"])}
			if kind.ID == "" {
				continue
			}
			kindKey := flowID + ".operations." + kind.ID
			apiSeen := map[string]bool{}
			for _, rawStep := range asList(kindDoc["steps"]) {
				step := asMap(rawStep)
				for _, opID := range stringList(step["protocols"]) {
					if apiSeen[opID] {
						continue
					}
					apiSeen[opID] = true
					if op, ok := idx.httpOps[opID]; ok {
						kind.APIs = append(kind.APIs, op)
					}
				}
			}
			ruleSeen := map[string]bool{}
			for _, rawStep := range asList(kindDoc["steps"]) {
				step := asMap(rawStep)
				for _, rawRule := range asList(step["rules"]) {
					item := asMap(rawRule)
					ruleID := stringValue(item["rule"])
					if ruleID == "" {
						continue
					}
					ruleDoc := rules[ruleID]
					if ruleSeen[ruleID] {
						for i := range kind.Rules {
							if kind.Rules[i].ID != ruleID {
								continue
							}
							implSet := map[string]bool{}
							for _, svc := range kind.Rules[i].ImplementedBy {
								implSet[svc] = true
							}
							for _, svc := range stringList(ruleDoc["implemented_by"]) {
								implSet[svc] = true
							}
							for _, svc := range stringList(item["implemented_by"]) {
								implSet[svc] = true
							}
							merged := make([]string, 0, len(implSet))
							for svc := range implSet {
								merged = append(merged, svc)
							}
							sort.Strings(merged)
							kind.Rules[i].ImplementedBy = merged
							break
						}
						continue
					}
					ruleSeen[ruleID] = true
					if ruleDoc == nil {
						continue
					}
					kind.Rules = append(kind.Rules, Rule{
						ID:            ruleID,
						Kind:          stringValue(ruleDoc["kind"]),
						Layers:        stringList(ruleDoc["layers"]),
						Summary:       stringValue(ruleDoc["summary"]),
						Errors:        stringList(ruleDoc["errors"]),
						ImplementedBy: mergeFlowList(stringList(ruleDoc["implemented_by"]), stringList(item["implemented_by"])),
					})
				}
			}
			for _, pageID := range pageIDs {
				for _, actionName := range sortedKeys(mapKeys(asMap(idx.pages[pageID]["actions"]))) {
					action := asMap(asMap(idx.pages[pageID]["actions"])[actionName])
					if stringValue(action["operation"]) != kindKey {
						continue
					}
					trigger := Trigger{Page: pageID, Action: actionName}
					for _, rawCall := range asList(action["calls"]) {
						callDoc := asMap(rawCall)
						trigger.Calls = append(trigger.Calls, Call{
							Capability: stringValue(callDoc["capability"]),
							Operation:  stringValue(callDoc["operation"]),
							Params:     paramList(callDoc["params"]),
						})
					}
					for _, rawEffect := range asList(action["effects"]) {
						e := asMap(rawEffect)
						trigger.Effects = append(trigger.Effects, Effect{
							Effect:  stringValue(e["effect"]),
							Route:   stringValue(e["route"]),
							Widget:  stringValue(e["widget"]),
							Sources: stringList(e["sources"]),
						})
					}
					for _, rawErr := range asList(action["on_error"]) {
						e := asMap(rawErr)
						trigger.OnError = append(trigger.OnError, ErrorUI{
							Error: stringValue(e["error"]),
							UI:    stringValue(e["ui"]),
						})
					}
					kind.Triggers = append(kind.Triggers, trigger)
				}
			}
			kind.Services = serviceClosure(idx, kind.APIs)
			flow.Operations = append(flow.Operations, kind)
		}
		doc.Flows = append(doc.Flows, flow)
	}
	return doc, nil
}

func mapKeys(m map[string]any) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

func loadIndex(root string) (*index, error) {
	idx := &index{
		pages:    map[string]map[string]any{},
		httpOps:  map[string]API{},
		services: map[string]map[string]any{},
		queries:  map[string]Query{},
	}
	for _, file := range glob(root, "contracts/features/pages/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		if id := stringValue(doc["id"]); id != "" {
			idx.pages[id] = doc
		}
	}
	for _, file := range glob(root, "contracts/capabilities/protocols/http/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		contractid.NormalizeHTTPDoc(doc)
		mountPath := stringValue(asMap(doc["mount"])["path"])
		for path, rawItem := range asMap(doc["paths"]) {
			for method, rawOp := range asMap(rawItem) {
				op := asMap(rawOp)
				id := stringValue(op["id"])
				if id == "" {
					continue
				}
				idx.httpOps[id] = API{
					ID:      id,
					Method:  strings.ToUpper(method),
					Path:    joinPath(mountPath, path),
					Service: stringValue(op["service"]),
				}
			}
		}
	}
	for _, file := range glob(root, "contracts/capabilities/services/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID := stringValue(doc["id"])
		for _, raw := range asList(doc["services"]) {
			item := asMap(raw)
			name := stringValue(item["id"])
			if fileID != "" && name != "" {
				idx.services[fileID+".services."+name] = item
			}
		}
	}
	for _, file := range glob(root, "contracts/data/queries/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID := stringValue(doc["id"])
		for _, raw := range asList(doc["queries"]) {
			item := asMap(raw)
			name := stringValue(item["id"])
			if fileID == "" || name == "" {
				continue
			}
			q := Query{ID: fileID + ".queries." + name}
			for _, rawTable := range asList(item["tables"]) {
				table := asMap(rawTable)
				id := stringValue(table["table"])
				if id == "" {
					continue
				}
				q.Tables = append(q.Tables, id)
				if write, _ := table["write"].(bool); write {
					q.Writes = append(q.Writes, id)
				}
			}
			idx.queries[q.ID] = q
		}
	}
	return idx, nil
}

func actionDoc(idx *index, pageID, action string) map[string]any {
	page := idx.pages[pageID]
	if page == nil {
		return nil
	}
	return asMap(asMap(page["actions"])[action])
}

func serviceClosure(idx *index, apis []API) []Service {
	roots := map[string]bool{}
	for _, api := range apis {
		if api.Service != "" {
			roots[api.Service] = true
		}
	}
	seen := map[string]bool{}
	var visit func(string)
	visit = func(serviceID string) {
		if serviceID == "" || seen[serviceID] {
			return
		}
		seen[serviceID] = true
		item := idx.services[serviceID]
		for _, ref := range stringList(item["services"]) {
			visit(ref)
		}
		for _, raw := range asList(item["steps"]) {
			step := asMap(raw)
			if ref := stringValue(step["service"]); ref != "" {
				visit(ref)
			}
			for _, ref := range stringList(step["services"]) {
				visit(ref)
			}
		}
	}
	for id := range roots {
		visit(id)
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]Service, 0, len(ids))
	for _, id := range ids {
		item := idx.services[id]
		svc := Service{ID: id}
		querySeen := map[string]bool{}
		eventSeen := map[string]bool{}
		lifecycleSeen := map[string]bool{}
		errorSeen := map[string]bool{}
		ruleSeen := map[string]bool{}
		for _, raw := range asList(item["steps"]) {
			step := asMap(raw)
			kind := stringValue(step["kind"])
			switch kind {
			case "logic", "when":
				for _, rawRule := range asList(step["rules"]) {
					rule := asMap(rawRule)
					if id := stringValue(rule["rule"]); id != "" {
						ruleSeen[id] = true
					}
				}
			case "query":
				if qid := stringValue(step["query"]); qid != "" {
					querySeen[qid] = true
				}
			case "service":
				if ref := stringValue(step["service"]); ref != "" {
					svc.Calls = append(svc.Calls, ref)
				}
			}
			for _, ref := range stringList(step["services"]) {
				svc.Calls = append(svc.Calls, ref)
			}
			for _, rawEvent := range asList(step["events"]) {
				e := asMap(rawEvent)
				if id := stringValue(e["ref"]); id != "" {
					eventSeen[id] = true
				}
			}
			for _, rawLifecycle := range asList(step["lifecycles"]) {
				if id := stringValue(rawLifecycle); id != "" {
					lifecycleSeen[id] = true
				}
			}
			for _, rawErr := range asList(step["errors"]) {
				if code := stringValue(rawErr); code != "" {
					errorSeen[code] = true
				}
			}
		}
		for qid := range querySeen {
			if q, ok := idx.queries[qid]; ok {
				svc.Queries = append(svc.Queries, q)
			}
		}
		sort.Slice(svc.Queries, func(i, j int) bool { return svc.Queries[i].ID < svc.Queries[j].ID })
		svc.Rules = sortedKeys(ruleSeen)
		svc.Events = sortedKeys(eventSeen)
		svc.Lifecycles = sortedKeys(lifecycleSeen)
		svc.Errors = sortedKeys(errorSeen)
		svc.Calls = uniqueSorted(svc.Calls)
		out = append(out, svc)
	}
	return out
}

func paramList(raw any) []Param {
	var out []Param
	for name, rawParam := range asMap(raw) {
		param := asMap(rawParam)
		out = append(out, Param{
			Name:     name,
			From:     stringValue(param["from"]),
			Required: boolValue(param["required"]),
			Optional: boolValue(param["optional"]),
			Type:     stringValue(param["type"]),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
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
	m, ok := normalizeKeys(raw).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: top-level map required", path)
	}
	return m, nil
}

func normalizeKeys(v any) any {
	switch value := v.(type) {
	case map[string]any:
		for k, child := range value {
			value[k] = normalizeKeys(child)
		}
		return value
	case map[any]any:
		out := map[string]any{}
		for k, child := range value {
			out[fmt.Sprint(k)] = normalizeKeys(child)
		}
		return out
	case []any:
		for i, child := range value {
			value[i] = normalizeKeys(child)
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

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func boolValue(v any) bool {
	b, _ := v.(bool)
	return b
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

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func uniqueSorted(values []string) []string {
	set := map[string]bool{}
	for _, value := range values {
		set[value] = true
	}
	return sortedKeys(set)
}

func joinPath(prefix, path string) string {
	if prefix == "" || prefix == "/" {
		return path
	}
	return strings.TrimRight(prefix, "/") + "/" + strings.TrimLeft(path, "/")
}

func glob(root, pattern string) []string {
	files, _ := filepath.Glob(filepath.Join(root, pattern))
	sort.Strings(files)
	return files
}
