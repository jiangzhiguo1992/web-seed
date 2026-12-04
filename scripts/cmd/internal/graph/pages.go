// pages.go 生成 feature.pages 的 page.refs 跨页引用索引。
//
// 入边/出边只来自结构化引用：feature.routes 的挂载、actions.steps 的
// navigate/open_page、以及宿主↔弹窗的 topic 广播；手写内容由 gen-graph 覆盖，
// checker 与 gen-graph -check 负责双向对账。
package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// PageRef 是 page.refs 的一条引用；Target 是页面或路由 ID。
type PageRef struct {
	Target string
	Kind   string
	Value  string
}

// PageRefs 是单个页面的入边/出边集合。
type PageRefs struct {
	Inbound  []PageRef
	Outbound []PageRef
}

var pageRefKindOrder = map[string]int{
	"route":    0,
	"navigate": 1,
	"dialog":   2,
	"drawer":   3,
	"topic":    4,
}

// computePageRefs 扫描 routes 与 pages，计算 page.refs。
func computePageRefs(root string) (map[string]PageRefs, map[string]string, error) {
	pageTarget, err := resolveTarget(root, "feature.pages")
	if err != nil {
		return nil, nil, err
	}
	if info, err := os.Stat(filepath.Join(root, pageTarget.dir)); err != nil || !info.IsDir() {
		return nil, nil, fmt.Errorf("%s: missing feature.pages target dir %s", root, pageTarget.dir)
	}

	routeToPage := map[string]string{}
	routes, err := loadYAML(filepath.Join(root, "contracts/features/routes.yaml"))
	if err != nil {
		return nil, nil, err
	}
	for _, raw := range asList(routes["routes"]) {
		route, _ := asMap(raw)
		id, _ := route["id"].(string)
		page, _ := route["page"].(string)
		if id == "" || page == "" {
			continue
		}
		routeToPage["feature.routes.routes."+id] = page
	}

	type pageDoc struct {
		id           string
		file         string
		presentation string
		doc          map[string]any
	}
	pages := map[string]*pageDoc{}
	files := map[string]string{}
	for _, f := range glob(root, filepath.Join(pageTarget.dir, pageTarget.glob)) {
		if filepath.Base(f) == "_base.yaml" {
			continue
		}
		doc, err := loadYAML(f)
		if err != nil {
			return nil, nil, err
		}
		id, _ := doc["id"].(string)
		if id == "" {
			continue
		}
		page, _ := asMap(doc["page"])
		presentation, _ := page["presentation"].(string)
		pages[id] = &pageDoc{id: id, file: rel(root, f), presentation: presentation, doc: doc}
		files[id] = rel(root, f)
	}

	opens := map[string]map[string]bool{}
	addOpen := func(from, to string) {
		if from == "" || to == "" || from == to {
			return
		}
		if opens[from] == nil {
			opens[from] = map[string]bool{}
		}
		opens[from][to] = true
	}

	type pageSets struct {
		inbound  map[string]bool
		outbound map[string]bool
	}
	sets := map[string]*pageSets{}
	setFor := func(id string) *pageSets {
		if sets[id] == nil {
			sets[id] = &pageSets{inbound: map[string]bool{}, outbound: map[string]bool{}}
		}
		return sets[id]
	}
	addInbound := func(target, from, kind, value string) {
		setFor(target).inbound[from+"\x00"+kind+"\x00"+value] = true
	}
	addOutbound := func(from, target, kind, value string) {
		setFor(from).outbound[target+"\x00"+kind+"\x00"+value] = true
	}

	publishers := map[string]map[string]bool{}
	subscribers := map[string]map[string]bool{}
	for _, page := range pages {
		if routeID := routeForPage(routeToPage, page.id); routeID != "" {
			addInbound(page.id, routeID, "route", "route")
		}
		actions, _ := asMap(page.doc["actions"])
		for _, rawAction := range actions {
			action, _ := asMap(rawAction)
			for _, rawStep := range asList(action["steps"]) {
				step, _ := asMap(rawStep)
				kind, _ := step["kind"].(string)
				switch kind {
				case "navigate":
					route, _ := step["route"].(string)
					target := routeToPage[route]
					if target == "" {
						continue
					}
					addOutbound(page.id, target, "navigate", "route")
					addInbound(target, page.id, "navigate", "route")
				case "open_page":
					target, _ := step["page"].(string)
					targetPage := pages[target]
					if targetPage == nil {
						continue
					}
					refKind := targetPage.presentation
					if refKind != "dialog" && refKind != "drawer" {
						continue
					}
					value := pageSignatureValue(targetPage.doc, page.id)
					addOutbound(page.id, target, refKind, value)
					addInbound(target, page.id, refKind, value)
					addOpen(page.id, target)
				case "emit":
					topic, _ := step["topic"].(string)
					if topic == "" {
						continue
					}
					if publishers[topic] == nil {
						publishers[topic] = map[string]bool{}
					}
					publishers[topic][page.id] = true
				}
			}
		}
		topics, _ := asMap(page.doc["topics"])
		for topic, rawTopic := range topics {
			topicDoc, _ := asMap(rawTopic)
			for range asList(topicDoc["subscribe"]) {
				if subscribers[topic] == nil {
					subscribers[topic] = map[string]bool{}
				}
				subscribers[topic][page.id] = true
			}
		}
	}

	for topic, fromPages := range publishers {
		for from := range fromPages {
			for to := range subscribers[topic] {
				if from == to {
					continue
				}
				if !opens[from][to] && !opens[to][from] {
					continue
				}
				addOutbound(from, to, "topic", topic)
				addInbound(to, from, "topic", topic)
			}
		}
	}

	out := map[string]PageRefs{}
	for id := range pages {
		refs := PageRefs{
			Inbound:  pageRefsFromSet(setFor(id).inbound),
			Outbound: pageRefsFromSet(setFor(id).outbound),
		}
		out[id] = refs
	}
	return out, files, nil
}

func routeForPage(routeToPage map[string]string, page string) string {
	for route, target := range routeToPage {
		if target == page {
			return route
		}
	}
	return ""
}

func pageRefsFromSet(set map[string]bool) []PageRef {
	refs := make([]PageRef, 0, len(set))
	for key := range set {
		parts := strings.SplitN(key, "\x00", 3)
		if len(parts) != 3 {
			continue
		}
		refs = append(refs, PageRef{Target: parts[0], Kind: parts[1], Value: parts[2]})
	}
	sort.Slice(refs, func(i, j int) bool {
		oi, oj := pageRefKindOrder[refs[i].Kind], pageRefKindOrder[refs[j].Kind]
		if oi != oj {
			return oi < oj
		}
		return refs[i].Target < refs[j].Target
	})
	return refs
}

func samePageRefs(a, b []PageRef) bool {
	if len(a) != len(b) {
		return false
	}
	index := map[string]bool{}
	for _, ref := range a {
		index[ref.Target+"\x00"+ref.Kind+"\x00"+ref.Value] = true
	}
	for _, ref := range b {
		if !index[ref.Target+"\x00"+ref.Kind+"\x00"+ref.Value] {
			return false
		}
	}
	return true
}

func formatPageRefs(refs []PageRef) string {
	out := make([]string, len(refs))
	for i, ref := range refs {
		out[i] = ref.Kind + ":" + ref.Target + ":" + ref.Value
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func pageRefsValue(doc map[string]any) (PageRefs, bool) {
	page, ok := asMap(doc["page"])
	if !ok {
		return PageRefs{}, false
	}
	raw, ok := page["refs"]
	if !ok {
		return PageRefs{}, false
	}
	refsMap, _ := asMap(raw)
	parse := func(key string) []PageRef {
		var out []PageRef
		for _, item := range asList(refsMap[key]) {
			m, _ := asMap(item)
			target, _ := m["from"].(string)
			if target == "" {
				target, _ = m["to"].(string)
			}
			kind, _ := m["kind"].(string)
			value, _ := m["value"].(string)
			if target != "" && kind != "" {
				out = append(out, PageRef{Target: target, Kind: kind, Value: value})
			}
		}
		return out
	}
	return PageRefs{Inbound: parse("inbound"), Outbound: parse("outbound")}, true
}

func syncPageRefsFile(path string, refs PageRefs) (bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	doc := map[string]any{}
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	if cur, ok := pageRefsValue(doc); ok && samePageRefs(cur.Inbound, refs.Inbound) && samePageRefs(cur.Outbound, refs.Outbound) {
		return false, nil
	}
	out, err := applyPageRefs(src, refs)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, writeAtomic(path, out)
}

func applyPageRefs(src []byte, refs PageRefs) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, fmt.Errorf("empty document")
	}
	root := doc.Content[0]
	_, pageEnd, page, ok := topLevelNode(root, "page", totalLines(src))
	if !ok || page.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("missing page mapping")
	}
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	start, end, found := mappingKeyRange(page, "refs", pageEnd)
	block := renderPageRefsBlock(refs)
	if found {
		return replaceLines(lines, start, end, block), nil
	}
	after := "presentation"
	if _, _, ok := mappingKeyRange(page, "params", pageEnd); ok {
		after = "params"
	}
	if _, _, ok := mappingKeyRange(page, "returns", pageEnd); ok {
		after = "returns"
	}
	return insertLines(lines, mappingInsertLine(page, after, pageEnd), block), nil
}

func renderPageRefsBlock(refs PageRefs) []string {
	lines := []string{"  refs:"}
	lines = append(lines, renderPageRefList("    inbound", "from", refs.Inbound)...)
	lines = append(lines, renderPageRefList("    outbound", "to", refs.Outbound)...)
	return lines
}

func renderPageRefList(header, key string, refs []PageRef) []string {
	if len(refs) == 0 {
		return []string{header + ": []"}
	}
	lines := []string{header + ":"}
	for _, ref := range refs {
		value := ""
		if ref.Value != "" {
			value = fmt.Sprintf(", value: %s", ref.Value)
		}
		lines = append(lines, fmt.Sprintf("      - { %s: %s, kind: %s%s }", key, ref.Target, ref.Kind, value))
	}
	return lines
}

// pageSignatureValue 返回页面是否声明了指定来源的 params/returns 签名。
func pageSignatureValue(doc map[string]any, key string) string {
	page, _ := asMap(doc["page"])
	params, _ := asMap(page["params"])
	if _, ok := params[key]; ok {
		return key
	}
	returns, _ := asMap(page["returns"])
	if _, ok := returns[key]; ok {
		return key
	}
	return ""
}
