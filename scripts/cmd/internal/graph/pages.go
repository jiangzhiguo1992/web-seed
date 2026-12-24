// pages.go 生成 feature.pages/iframes/popups 的 info.routes 跨容器引用索引。
package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/yamlstyle"
)

// PageRef 是 info.routes 的一条引用；Target 是 step ID 或固定值 * / index，Value 是签名 key。
type PageRef struct {
	Target string
	Value  string
}

// PageRefs 是单个页面类契约的跨容器关系集合。
type PageRefs struct {
	Entry   []PageRef
	Exit    []PageRef
	Pages   []PageRef
	Iframes []PageRef
	Popups  []PageRef
}

type pageDoc struct {
	id   string
	file string
	doc  map[string]any
}

func featureTargets(root string) ([]scanTarget, error) {
	var out []scanTarget
	for _, typ := range []string{"feature.pages", "feature.iframes", "feature.popups"} {
		t, err := resolveTarget(root, typ)
		if err != nil {
			// Older small fixtures only declare feature.pages; production has all three.
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

func loadContainerDocs(root string) (map[string]*pageDoc, map[string]string, error) {
	targets, err := featureTargets(root)
	if err != nil {
		return nil, nil, err
	}
	docs := map[string]*pageDoc{}
	files := map[string]string{}
	for _, t := range targets {
		for _, f := range glob(root, filepath.Join(t.dir, t.glob)) {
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
			if _, exists := docs[id]; exists {
				return nil, nil, fmt.Errorf("duplicate feature container %s", id)
			}
			r := rel(root, f)
			docs[id] = &pageDoc{id: id, file: r, doc: doc}
			files[id] = r
		}
	}
	return docs, files, nil
}

// computePageRefs 扫描 routes 与三类页面容器，计算 info.routes。
func computePageRefs(root string) (map[string]PageRefs, map[string]string, error) {
	docs, files, err := loadContainerDocs(root)
	if err != nil {
		return nil, nil, err
	}
	routes, err := loadYAML(filepath.Join(root, "contracts/features/routes.yaml"))
	if err != nil {
		return nil, nil, err
	}
	type sets struct{ entry, exit, pages, iframes, popups map[string]bool }
	ss := map[string]*sets{}
	get := func(id string) *sets {
		if ss[id] == nil {
			ss[id] = &sets{map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}}
		}
		return ss[id]
	}
	addKV := func(m map[string]bool, a, b string) {
		if a != "" || b != "" {
			m[a+"\x00"+b] = true
		}
	}
	for _, p := range docs {
		actions, _ := asMap(p.doc["actions"])
		for actionName, rawAction := range actions {
			action, _ := asMap(rawAction)
			from := p.id + ".actions." + actionName
			for _, rawStep := range asList(action["steps"]) {
				step, _ := asMap(rawStep)
				stepID, _ := step["id"].(string)
				if stepID != "" {
					for _, rawErr := range asList(step["errors"]) {
						errEntry, _ := asMap(rawErr)
						show, _ := asMap(errEntry["show"])
						switch stringValue(show["kind"]) {
						case "alert", "toast":
							if t := docs[stringValue(show["target"])]; t != nil {
								addKV(get(t.id).entry, from+".steps."+stepID, "")
							}
						}
					}
				}
				if stringValue(step["kind"]) != "views" {
					continue
				}
				if stepID == "" {
					continue
				}
				view, _ := asMap(step["views"])
				kind, _ := view["kind"].(string)
				targetID, _ := view["target"].(string)
				stepRef := from + ".steps." + stepID
				target := docs[targetID]
				if target == nil {
					continue
				}
				sig := func(wantReturns bool) string {
					if wantReturns {
						return pageReturnSignature(target.doc, stepOutputIDs(step))
					}
					return pageParamSignature(target.doc, stepInputIDs(step))
				}
				switch kind {
				case "page_in":
					if strings.HasPrefix(targetID, "feature.pages.") {
						addKV(get(targetID).entry, stepRef, sig(false))
						addKV(get(p.id).pages, targetID, stepRef)
					}
				case "iframe_in":
					if strings.HasPrefix(targetID, "feature.iframes.") {
						addKV(get(targetID).entry, stepRef, sig(false))
						addKV(get(p.id).iframes, targetID, stepRef)
					}
				case "popup_in":
					if strings.HasPrefix(targetID, "feature.popups.") {
						addKV(get(targetID).entry, stepRef, sig(false))
						addKV(get(p.id).popups, targetID, stepRef)
					}
				case "page_out":
					if strings.HasPrefix(targetID, "feature.pages.") {
						addKV(get(targetID).exit, stepRef, sig(true))
					}
				case "iframe_out":
					if strings.HasPrefix(targetID, "feature.iframes.") {
						addKV(get(targetID).exit, stepRef, sig(true))
					}
				case "popup_out":
					if strings.HasPrefix(targetID, "feature.popups.") {
						addKV(get(targetID).exit, stepRef, sig(true))
					}
				}
			}
		}
	}
	if index := indexPageID(root, routes); index != "" && docs[index] != nil {
		addKV(get(index).entry, "index", "")
		addKV(get(index).exit, "index", "")
	}
	if notFound, _ := routes["not_found"].(string); notFound != "" && docs[notFound] != nil {
		addKV(get(notFound).entry, "*", "")
	}
	// 内联页面通过 page_widget.widget 嵌入宿主：与宿主一起打开/关闭时，
	// entry/exit 继承宿主的路由（可传递）；iframe_in/out 独立打开关闭的引用已在上面并入。
	for changed := true; changed; {
		changed = false
		for parentID, parent := range docs {
			for childID := range embeddedIframeRefs(parent.doc["ui"]) {
				if childID == parentID || docs[childID] == nil {
					continue
				}
				for _, edge := range []struct {
					from, to map[string]bool
				}{
					{get(parentID).entry, get(childID).entry},
					{get(parentID).exit, get(childID).exit},
				} {
					before := len(edge.to)
					for key := range edge.from {
						edge.to[key] = true
					}
					if len(edge.to) != before {
						changed = true
					}
				}
			}
		}
	}
	out := map[string]PageRefs{}
	for id := range docs {
		s := get(id)
		out[id] = PageRefs{Entry: pageRefsFromSet(s.entry), Exit: pageRefsFromSet(s.exit), Pages: pageRefsFromSet(s.pages), Iframes: pageRefsFromSet(s.iframes), Popups: pageRefsFromSet(s.popups)}
	}
	return out, files, nil
}

func embeddedIframeRefs(raw any) map[string]bool {
	out := map[string]bool{}
	var walk func(any)
	walk = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			if ref, _ := typed["widget"].(string); strings.HasPrefix(ref, "feature.iframes.") {
				out[ref] = true
			}
			for _, child := range typed {
				walk(child)
			}
		case []any:
			for _, child := range typed {
				walk(child)
			}
		}
	}
	walk(raw)
	return out
}

func indexPageID(root string, routes map[string]any) string {
	targetPath := ""
	for _, raw := range asList(routes["redirects"]) {
		item, _ := asMap(raw)
		if from, _ := item["from"].(string); from == "/" {
			targetPath, _ = item["to"].(string)
			break
		}
	}
	if targetPath == "" {
		return ""
	}
	for _, route := range routeItemsWithClient(root, routes) {
		if path, _ := route.Item["path"].(string); path == targetPath {
			if page, _ := route.Item["page"].(string); page != "" {
				return page
			}
		}
	}
	return ""
}

func pageRefsFromSet(set map[string]bool) []PageRef {
	refs := make([]PageRef, 0, len(set))
	for k := range set {
		parts := strings.SplitN(k, "\x00", 2)
		if len(parts) == 2 {
			refs = append(refs, PageRef{parts[0], parts[1]})
		}
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Target != refs[j].Target {
			return refs[i].Target < refs[j].Target
		}
		return refs[i].Value < refs[j].Value
	})
	return refs
}
func samePageRefs(a, b []PageRef) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]bool{}
	for _, x := range a {
		m[x.Target+"\x00"+x.Value] = true
	}
	for _, x := range b {
		if !m[x.Target+"\x00"+x.Value] {
			return false
		}
	}
	return true
}
func formatPageRefs(refs []PageRef) string {
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		v := r.Value
		if v == "" {
			v = "-"
		}
		out = append(out, r.Target+":"+v)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

type graphRouteEntry struct {
	Client, Category string
	Item             map[string]any
}

func routeItemsWithClient(root string, doc map[string]any) []graphRouteEntry {
	known := map[string]bool{"id": true, "summary": true, "schema_version": true, "stability": true, "do_not": true, "redirects": true, "not_found": true}
	if schema, _, err := contractspec.LoadSchemaByType(root, "feature.routes"); err == nil {
		known = map[string]bool{}
		for _, f := range schema.Fields {
			if !f.RootMap {
				known[f.Name] = true
			}
		}
	}
	keys := []string{}
	for k := range doc {
		if !known[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var out []graphRouteEntry
	for _, client := range keys {
		cats, _ := asMap(doc[client])
		for _, cat := range []string{"index", "pages", "iframes", "popups"} {
			for _, raw := range asList(cats[cat]) {
				if item, _ := asMap(raw); item != nil {
					out = append(out, graphRouteEntry{client, cat, item})
				}
			}
		}
	}
	return out
}

func pageRefsValue(doc map[string]any) (PageRefs, bool) {
	info, ok := asMap(doc["info"])
	if !ok {
		return PageRefs{}, false
	}
	raw, ok := info["routes"]
	if !ok {
		return PageRefs{}, false
	}
	refsMap, _ := asMap(raw)
	parseEntry := func(key string) []PageRef {
		var out []PageRef
		for _, it := range asList(refsMap[key]) {
			m, _ := asMap(it)
			t, _ := m["action"].(string)
			v, _ := m["value"].(string)
			if t != "" {
				out = append(out, PageRef{t, v})
			}
		}
		return out
	}
	parseEffect := func(key string) []PageRef {
		var out []PageRef
		for _, it := range asList(refsMap[key]) {
			m, _ := asMap(it)
			t, _ := m["target"].(string)
			a, _ := m["action"].(string)
			if t != "" {
				out = append(out, PageRef{t, a})
			}
		}
		return out
	}
	return PageRefs{Entry: parseEntry("entry"), Exit: parseEntry("exit"), Pages: parseEffect("pages"), Iframes: parseEffect("iframes"), Popups: parseEffect("popups")}, true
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
	cur, ok := pageRefsValue(doc)
	if ok && samePageRefs(cur.Entry, refs.Entry) && samePageRefs(cur.Exit, refs.Exit) && samePageRefs(cur.Pages, refs.Pages) && samePageRefs(cur.Iframes, refs.Iframes) && samePageRefs(cur.Popups, refs.Popups) {
		return false, nil
	}
	order := featureInfoFieldOrder(path, doc)
	out, err := applyPageRefsOrdered(src, refs, order)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, writeAtomic(path, out)
}

func applyPageRefs(src []byte, refs PageRefs) ([]byte, error) {
	return applyPageRefsOrdered(src, refs, nil)
}

// featureInfoFieldOrder 从 _meta/<feature type>.yaml 读取 info 子字段顺序；
// 生成器不得内置字段顺序表，模板调整后插入位置必须自动跟随。
func featureInfoFieldOrder(path string, doc map[string]any) []string {
	slash := filepath.ToSlash(path)
	at := strings.Index(slash, "/contracts/")
	if at < 0 {
		return nil
	}
	root := filepath.FromSlash(slash[:at])
	id, _ := doc["id"].(string)
	parts := strings.SplitN(id, ".", 3)
	if len(parts) < 2 {
		return nil
	}
	schema, _, err := contractspec.LoadSchemaByType(root, parts[0]+"."+parts[1])
	if err != nil {
		return nil
	}
	info, ok := contractspec.FindField(schema.Fields, "info")
	if !ok {
		return nil
	}
	out := make([]string, 0, len(info.Fields))
	for _, field := range info.Fields {
		out = append(out, field.Name)
	}
	return out
}

func applyPageRefsOrdered(src []byte, refs PageRefs, infoOrder []string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, fmt.Errorf("empty document")
	}
	root := doc.Content[0]
	_, infoEnd, info, ok := topLevelNode(root, "info", totalLines(src))
	if !ok || info.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("missing info mapping")
	}
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	start, boundary, found := mappingKeyBoundary(info, "routes", infoEnd)
	block := renderPageRefsBlock(refs)
	if found {
		end := trimTrailingBlankComments(lines, start, boundary)
		return yamlstyle.SpaceEmptyCollections(replaceLines(lines, start, end, block)), nil
	}
	// 按模板找到 routes 前后第一个已存在字段：优先插到后置字段之前，否则插到前置字段之后。
	after, before := "", ""
	passedRoutes := false
	for _, k := range infoOrder {
		if k == "routes" {
			passedRoutes = true
			continue
		}
		rangeStart, _, exists := mappingKeyBoundary(info, k, infoEnd)
		if !exists {
			continue
		}
		if !passedRoutes {
			after = k
		} else if before == "" {
			before = k
			return yamlstyle.SpaceEmptyCollections(insertLines(lines, rangeStart, block)), nil
		}
	}
	if after != "" {
		return yamlstyle.SpaceEmptyCollections(insertLines(lines, mappingInsertLine(info, after, infoEnd, lines), block)), nil
	}
	return yamlstyle.SpaceEmptyCollections(insertLines(lines, mappingInsertLine(info, "", infoEnd, lines), block)), nil
}

func renderPageRefsBlock(refs PageRefs) []string {
	lines := []string{"  routes:"}
	lines = append(lines, renderPageRefList("    entry", "action", refs.Entry)...)
	lines = append(lines, renderPageRefList("    exit", "action", refs.Exit)...)
	lines = append(lines, renderPageRefList("    pages", "target", refs.Pages)...)
	lines = append(lines, renderPageRefList("    iframes", "target", refs.Iframes)...)
	lines = append(lines, renderPageRefList("    popups", "target", refs.Popups)...)
	return lines
}
func renderPageRefList(header, key string, refs []PageRef) []string {
	if len(refs) == 0 {
		return []string{header + ": [ ]"}
	}
	lines := []string{header + ":"}
	for _, ref := range refs {
		if key == "target" {
			lines = append(lines, fmt.Sprintf("      - { target: %s, action: %s }", ref.Target, ref.Value))
			continue
		}
		v := ""
		if ref.Value != "" {
			v = ", value: " + ref.Value
		}
		target := ref.Target
		if target == "*" {
			target = `"*"`
		}
		lines = append(lines, fmt.Sprintf("      - { action: %s%s }", target, v))
	}
	return lines
}
func stepInputIDs(step map[string]any) []string {
	var out []string
	for _, r := range asList(step["input"]) {
		m, _ := asMap(r)
		if id, _ := m["id"].(string); id != "" {
			out = append(out, id)
		}
	}
	return out
}
func stepOutputIDs(step map[string]any) []string {
	var out []string
	for _, r := range asList(step["output"]) {
		m, _ := asMap(r)
		if id, _ := m["id"].(string); id != "" {
			out = append(out, id)
		}
	}
	return out
}
func pageParamSignature(doc map[string]any, ids []string) string {
	info, _ := asMap(doc["info"])
	sigs, _ := asMap(info["params"])
	return signatureByKeys(sigs, ids)
}
func pageReturnSignature(doc map[string]any, ids []string) string {
	info, _ := asMap(doc["info"])
	sigs, _ := asMap(info["returns"])
	return signatureByKeys(sigs, ids)
}
func signatureByKeys(signatures map[string]any, ids []string) string {
	if len(signatures) == 0 {
		return ""
	}
	if len(ids) == 0 {
		for k, r := range signatures {
			if len(asList(r)) == 0 {
				return k
			}
		}
		return ""
	}
	have := map[string]bool{}
	for _, id := range ids {
		have[id] = true
	}
	if len(signatures) == 1 {
		for k, r := range signatures {
			ok := true
			ps := map[string]bool{}
			for _, it := range asList(r) {
				m, _ := asMap(it)
				if id, _ := m["id"].(string); id != "" {
					ps[id] = true
				}
			}
			for id := range have {
				if !ps[id] {
					ok = false
				}
			}
			if ok {
				return k
			}
		}
		return ""
	}
	var matches []string
	for k, r := range signatures {
		ok := true
		ps := map[string]bool{}
		for _, it := range asList(r) {
			m, _ := asMap(it)
			if id, _ := m["id"].(string); id != "" {
				ps[id] = true
			}
		}
		for id := range have {
			if !ps[id] {
				ok = false
			}
		}
		if ok {
			matches = append(matches, k)
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return ""
}
