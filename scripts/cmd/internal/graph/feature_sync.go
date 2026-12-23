package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/yamlstyle"
	"go.yaml.in/yaml/v4"
)

type derivedLists map[string]map[string][]string // file -> dotted path -> values

func containerBaseFiles(root string) ([]string, error) {
	var out []string
	targets, err := featureTargets(root)
	if err != nil {
		return nil, err
	}
	for _, t := range targets {
		out = append(out, glob(root, filepath.Join(t.dir, t.glob))...)
	}
	sort.Strings(out)
	return out, nil
}

func flowFiles(root string) []string {
	t, err := resolveTarget(root, "feature.flows")
	if err != nil {
		return nil
	}
	return glob(root, filepath.Join(t.dir, t.glob))
}

func derivedFeatureLists(root string) (derivedLists, error) {
	out := derivedLists{}
	docs := map[string]map[string]any{}
	fileByID := map[string]string{}
	filesBases, err := containerBaseFiles(root)
	if err != nil {
		return nil, err
	}
	for _, f := range filesBases {
		d, e := loadYAML(f)
		if e != nil {
			return nil, e
		}
		id, _ := d["id"].(string)
		if id == "" {
			continue
		}
		docs[id] = d
		r := rel(root, f)
		fileByID[id] = r
		out[r] = map[string][]string{}
	}
	flows := map[string]map[string]any{}
	flowByFile := map[string]string{}
	for _, f := range flowFiles(root) {
		d, e := loadYAML(f)
		if e != nil {
			return nil, e
		}
		id, _ := d["id"].(string)
		if id == "" {
			continue
		}
		flows[id] = d
		r := rel(root, f)
		flowByFile[id] = r
		out[r] = map[string][]string{}
	}
	topicsDoc, topicsErr := loadYAML(filepath.Join(root, "contracts/features/topics.yaml"))
	topicRefsByAction := map[string][]string{}
	topicSubsByContainer := map[string]map[string]bool{}
	if topicsErr == nil {
		for _, rt := range asList(topicsDoc["broadcasts"]) {
			tm, _ := asMap(rt)
			tid, _ := tm["id"].(string)
			if tid == "" {
				continue
			}
			full := "feature.topics.broadcasts." + tid
			for _, raw := range asList(tm["subscribers"]) {
				sub, _ := raw.(string)
				idx := strings.Index(sub, ".actions.")
				if idx <= 0 {
					continue
				}
				cid := sub[:idx]
				if topicSubsByContainer[cid] == nil {
					topicSubsByContainer[cid] = map[string]bool{}
				}
				topicSubsByContainer[cid][full] = true
				topicRefsByAction[sub] = append(topicRefsByAction[sub], full)
			}
		}
	}
	// container exports + used_by + info.flows + info.topics
	for id, d := range docs {
		file := fileByID[id]
		actions, _ := asMap(d["actions"])
		var exports []string
		used := map[string]map[string]bool{}
		add := func(action, ref string) {
			if action == "" || ref == "" {
				return
			}
			if used[action] == nil {
				used[action] = map[string]bool{}
			}
			used[action][ref] = true
		}
		sources, _ := asMap(d["sources"])
		for _, rs := range sources {
			sm, _ := asMap(rs)
			widgets := stringList(sm["widgets"])

			for _, ra := range asList(sm["actions"]) {
				am, _ := asMap(ra)
				a, _ := am["action"].(string)
				if !strings.HasPrefix(a, id+".actions.") {
					continue
				}
				action := strings.TrimPrefix(a, id+".actions.")
				for _, wp := range widgets {
					add(action, id+"."+wp)
				}
			}
		}
		slist := []string{"header", "footer", "nav", "aside", "body"}
		if strings.HasPrefix(id, "feature.iframes.") || strings.HasPrefix(id, "feature.popups.") {
			slist = []string{""}
		}
		var walk func([]any, string)
		walk = func(xs []any, prefix string) {
			for _, raw := range xs {
				m, _ := asMap(raw)
				wid, _ := m["id"].(string)
				path := prefix + "." + wid
				if prefix == "" {
					path = "ui." + wid
				}
				for _, rt := range asList(m["triggers"]) {
					tm, _ := asMap(rt)
					a, _ := tm["action"].(string)
					if strings.HasPrefix(a, id+".actions.") {
						add(strings.TrimPrefix(a, id+".actions."), id+"."+path)
					}
				}
				for _, fn := range []string{"enable", "visible", "on_showed", "on_hided", "on_refreshed"} {
					a, _ := m[fn].(string)
					if strings.HasPrefix(a, id+".actions.") {
						add(strings.TrimPrefix(a, id+".actions."), id+"."+path)
					}
				}
				walk(asList(m["children"]), path+".children")
			}
		}
		if strings.HasPrefix(id, "feature.iframes.") || strings.HasPrefix(id, "feature.popups.") {
			walk(asList(d["ui"]), "")
		} else {
			ui, _ := asMap(d["ui"])
			for _, s := range slist {
				walk(asList(ui[s]), "ui."+s)
			}
		}
		info, _ := asMap(d["info"])
		for _, rawInit := range asList(info["inits"]) {
			a, _ := rawInit.(string)
			if strings.HasPrefix(a, id+".actions.") {
				action := strings.TrimPrefix(a, id+".actions.")
				add(action, id+".info.inits."+action)
			}
		}
		flowRefs := map[string]bool{}
		for an, ra := range actions {
			am, _ := asMap(ra)
			exp, _ := am["export"].(bool)
			if exp {
				exports = append(exports, id+".actions."+an)
			}
			for _, ref := range topicRefsByAction[id+".actions."+an] {
				add(an, ref)
			}
			for _, rs := range asList(am["steps"]) {
				sm, _ := asMap(rs)
				if stringValue(sm["kind"]) != "operations" {
					continue
				}
				op := stringValue(sm["operation"])
				stepID := stringValue(sm["id"])
				if op != "" && stepID != "" {
					flowRefs[op+".steps."+stepID] = true
				}
			}
			vals := []string{}
			for v := range used[an] {
				vals = append(vals, v)
			}
			sort.Strings(vals)
			out[file]["actions."+an+".used_by"] = vals
		}
		sort.Strings(exports)
		out[file]["info.exports"] = exports
		flowsList := []string{}
		for ref := range flowRefs {
			flowsList = append(flowsList, ref)
		}
		sort.Strings(flowsList)
		out[file]["info.flows"] = flowsList
		topicsList := []string{}
		for ref := range topicSubsByContainer[id] {
			topicsList = append(topicsList, ref)
		}
		sort.Strings(topicsList)
		out[file]["info.topics"] = topicsList
	}
	// flow derived
	for id, d := range flows {
		file := flowByFile[id]
		pages := map[string]bool{}
		ifs := map[string]bool{}
		pops := map[string]bool{}
		protos := map[string]bool{}
		opused := map[string]map[string]bool{}
		var exports []string
		operations := asList(d["operations"])
		for _, ro := range operations {
			om, _ := asMap(ro)
			oid, _ := om["id"].(string)
			opid := id + ".operations." + oid
			if exp, _ := om["export"].(bool); exp {
				exports = append(exports, opid)
			}
			for _, rs := range asList(om["steps"]) {
				sm, _ := asMap(rs)
				if p, _ := sm["protocol"].(string); p != "" {
					protos[p] = true
				}
				if target, _ := sm["operation"].(string); target != "" {
					if opused[target] == nil {
						opused[target] = map[string]bool{}
					}
					opused[target][opid+".steps."+stringValue(sm["id"])] = true
				}
			}
		}
		for cid, cd := range docs {
			actions, _ := asMap(cd["actions"])
			for an, ra := range actions {
				am, _ := asMap(ra)
				for _, rs := range asList(am["steps"]) {
					sm, _ := asMap(rs)
					if stringValue(sm["kind"]) != "operations" {
						continue
					}
					op := stringValue(sm["operation"])
					if !strings.HasPrefix(op, id+".operations.") {
						continue
					}
					switch {
					case strings.HasPrefix(cid, "feature.pages."):
						pages[cid] = true
					case strings.HasPrefix(cid, "feature.iframes."):
						ifs[cid] = true
					case strings.HasPrefix(cid, "feature.popups."):
						pops[cid] = true
					}
					if opused[op] == nil {
						opused[op] = map[string]bool{}
					}
					opused[op][cid+".actions."+an+".steps."+stringValue(sm["id"])] = true
				}
			}
		}
		lists := map[string][]string{}
		for k, m := range map[string]map[string]bool{"pages": pages, "iframes": ifs, "popups": pops, "protocols": protos} {
			v := []string{}
			for x := range m {
				v = append(v, x)
			}
			sort.Strings(v)
			lists[k] = v
		}
		sort.Strings(exports)
		out[file]["info.pages"] = lists["pages"]
		out[file]["info.iframes"] = lists["iframes"]
		out[file]["info.popups"] = lists["popups"]
		out[file]["info.protocols"] = lists["protocols"]
		out[file]["info.exports"] = exports
		for _, ro := range operations {
			om, _ := asMap(ro)
			oid, _ := om["id"].(string)
			opid := id + ".operations." + oid
			v := []string{}
			for x := range opused[opid] {
				v = append(v, x)
			}
			sort.Strings(v)
			out[file]["operations."+oid+".used_by"] = v
		}
	}
	// topics publishers (subscribers are hand-written source of truth)
	if topicsErr == nil {
		tfile := rel(root, filepath.Join(root, "contracts/features/topics.yaml"))
		if out[tfile] == nil {
			out[tfile] = map[string][]string{}
		}
		for _, rt := range asList(topicsDoc["broadcasts"]) {
			tm, _ := asMap(rt)
			tid, _ := tm["id"].(string)
			pubs := map[string]bool{}
			for cid, cd := range docs {
				actions, _ := asMap(cd["actions"])
				for an, ra := range actions {
					am, _ := asMap(ra)
					for _, rs := range asList(am["steps"]) {
						sm, _ := asMap(rs)
						if stringValue(sm["kind"]) == "broadcasts" && stringValue(sm["broadcast"]) == "feature.topics.broadcasts."+tid {
							pubs[cid+".actions."+an+".steps."+stringValue(sm["id"])] = true
						}
					}
				}
			}
			pv := []string{}
			for x := range pubs {
				pv = append(pv, x)
			}
			sort.Strings(pv)
			out[tfile]["broadcasts."+tid+".publishers"] = pv
		}
	}
	return out, nil
}

func nodeMap(n *yaml.Node) map[string]*yaml.Node {
	out := map[string]*yaml.Node{}
	if n != nil && n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			out[n.Content[i].Value] = n.Content[i+1]
		}
	}
	return out
}
func nodeSeqValues(n *yaml.Node) []string {
	var out []string
	if n != nil {
		for _, x := range n.Content {
			if x.Kind == yaml.ScalarNode {
				out = append(out, x.Value)
			}
		}
	}
	return out
}
func setNodeSeq(m *yaml.Node, key string, vals []string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			n := m.Content[i+1]
			if len(vals) == 0 {
				n.Kind = yaml.SequenceNode
				n.Style = yaml.FlowStyle
				n.Content = nil
			} else {
				n.Kind = yaml.SequenceNode
				n.Style = 0
				n.Content = nil
				for _, v := range vals {
					n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v})
				}
			}
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key})
	n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	if len(vals) == 0 {
		n.Style = yaml.FlowStyle
	} else {
		for _, v := range vals {
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v})
		}
	}
	m.Content = append(m.Content, n)
}
func syncDerivedRoot(root string, check bool) ([]string, error) {
	lists, err := derivedFeatureLists(root)
	if err != nil {
		return nil, err
	}
	var changed, drift []string
	for file, pathvals := range lists {
		p := filepath.Join(root, file)
		src, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(src, &doc); err != nil {
			return nil, err
		}
		rootNode := doc.Content[0]
		mutated := false
		for path, vals := range pathvals {
			if setDerivedValue(rootNode, strings.Split(path, "."), vals) {
				mutated = true
			}
		}
		if check {
			var cur yaml.Node
			_ = yaml.Unmarshal(src, &cur)
			for path, vals := range pathvals {
				n := findNodePath(&cur, path)
				if !nodeSeqEquals(n, vals) {
					drift = append(drift, fmt.Sprintf("%s: %s must be %v, got %v; run make gen-graph", file, path, vals, nodeSeqValues(n)))
				}
			}
			continue
		}
		if !mutated {
			// 语义已一致时不得重编码整个文件；生成器必须保留手写排版、空行与 flow style。
			continue
		}
		b, err := marshalDerivedNode(&doc)
		if err != nil {
			return nil, err
		}
		if err := writeAtomic(p, b); err != nil {
			return nil, err
		}
		changed = append(changed, file)
	}
	return func() []string {
		if check {
			return drift
		}
		return changed
	}(), nil
}

// marshalDerivedNode keeps the two-space block style, blank-line sections and
// spaced flow collections used by source contracts.
func marshalDerivedNode(n *yaml.Node) ([]byte, error) {
	b, err := yaml.Dump(n, yaml.WithV3Defaults(), yaml.WithIndent(2), yaml.WithLineWidth(-1))
	if err != nil {
		return nil, err
	}
	return yamlstyle.FeatureDocument(b), nil
}
func nodeSeqEquals(n *yaml.Node, vals []string) bool {
	a := nodeSeqValues(n)
	if len(a) != len(vals) {
		return false
	}
	for i := range a {
		if a[i] != vals[i] {
			return false
		}
	}
	return true
}

func derivedSequenceNode(vals []string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	if len(vals) == 0 {
		seq.Style = yaml.FlowStyle
	} else {
		for _, v := range vals {
			seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v})
		}
	}
	return seq
}

// lookupDerivedChild supports both mapping keys and sequences of objects keyed by `id`.
func lookupDerivedChild(n *yaml.Node, key string) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.MappingNode {
		return nodeMap(n)[key]
	}
	if n.Kind == yaml.SequenceNode {
		for _, item := range n.Content {
			if item.Kind != yaml.MappingNode {
				continue
			}
			if id := nodeMap(item)["id"]; id != nil && id.Value == key {
				return item
			}
		}
	}
	return nil
}
func setDerivedValue(node *yaml.Node, parts []string, vals []string) bool {
	if len(parts) == 0 {
		return false
	}
	if len(parts) == 1 {
		if node.Kind != yaml.MappingNode {
			return false
		}
		for j := 0; j+1 < len(node.Content); j += 2 {
			if node.Content[j].Value != parts[0] {
				continue
			}
			if nodeSeqEquals(node.Content[j+1], vals) {
				return false
			}
			node.Content[j+1] = derivedSequenceNode(vals)
			return true
		}
		// The contract may intentionally omit a generated field in a fresh scaffold.
		node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: parts[0]}, derivedSequenceNode(vals))
		return true
	}
	child := lookupDerivedChild(node, parts[0])
	if child == nil {
		return false
	}
	return setDerivedValue(child, parts[1:], vals)
}
func findNodePath(doc *yaml.Node, path string) *yaml.Node {
	if len(doc.Content) == 0 {
		return nil
	}
	n := doc.Content[0]
	for _, p := range strings.Split(path, ".") {
		n = lookupDerivedChild(n, p)
		if n == nil {
			return nil
		}
	}
	return n
}
func checkFeatureDerived(root string) ([]string, error) {
	d, e := syncDerivedRoot(root, true)
	return d, e
}
func writeFeatureDerived(root string) ([]string, error) {
	d, e := syncDerivedRoot(root, false)
	return d, e
}
