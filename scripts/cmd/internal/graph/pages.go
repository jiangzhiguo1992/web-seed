// pages.go 生成 feature.pages/iframes/popups 的 info.routes 跨容器引用索引。
package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/yourorg/web-seed/scripts/cmd/internal/check"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/yamlstyle"
)

// PageEntry 是 info.routes.entry 的一条引用：
// page 使用 Action/Value，iframe 使用 View/Value，popup 使用 View/Action/Value。
type PageEntry struct {
	View   string
	Action string
	Value  string
}

// PageExit 是页面 info.routes.exit 的一条引用；仅 pages 使用。
type PageExit struct {
	Action string
	Value  string
}

// PageLink 是 info.routes.pages/popups 的一条出边。
type PageLink struct {
	Target string
	Action string
}

// PageRefs 是单个页面类契约的跨容器关系集合。
type PageRefs struct {
	Family  string
	Entry   []PageEntry
	Exit    []PageExit
	Pages   []PageLink
	Iframes []PageLink
	Popups  []PageLink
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

type pageRefSets struct {
	entry   map[PageEntry]bool
	exit    map[PageExit]bool
	pages   map[PageLink]bool
	iframes map[PageLink]bool
	popups  map[PageLink]bool
}

type graphIframeEmbedding struct {
	Ref  string
	Bind []string
}

// computePageRefs 扫描三类页面容器的 actions 与 page_widget 嵌入关系，计算 info.routes。
func computePageRefs(root string) (map[string]PageRefs, map[string]string, error) {
	docs, files, err := loadContainerDocs(root)
	if err != nil {
		return nil, nil, err
	}
	routes, err := loadYAML(filepath.Join(root, "contracts/features/routes.yaml"))
	if err != nil {
		return nil, nil, err
	}
	setsByID := map[string]*pageRefSets{}
	get := func(id string) *pageRefSets {
		if setsByID[id] == nil {
			setsByID[id] = &pageRefSets{
				entry: map[PageEntry]bool{}, exit: map[PageExit]bool{},
				pages: map[PageLink]bool{}, iframes: map[PageLink]bool{}, popups: map[PageLink]bool{},
			}
		}
		return setsByID[id]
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
					stepRef := from + ".steps." + stepID
					for _, rawErr := range asList(step["errors"]) {
						errEntry, _ := asMap(rawErr)
						show, _ := asMap(errEntry["show"])
						switch stringValue(show["kind"]) {
						case "alert", "toast":
							if t := docs[stringValue(show["target"])]; t != nil {
								get(t.id).entry[PageEntry{View: p.id, Action: stepRef}] = true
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
				switch kind {
				case "page_in":
					if strings.HasPrefix(targetID, "feature.pages.") {
						get(targetID).entry[PageEntry{Action: stepRef, Value: pageParamSignature(target.doc, stepInputIDs(step))}] = true
						get(p.id).pages[PageLink{Target: targetID, Action: stepRef}] = true
					}
				case "iframe_in":
					if strings.HasPrefix(targetID, "feature.iframes.") {
						get(targetID).entry[PageEntry{View: p.id, Value: pageParamSignature(target.doc, stepInputIDs(step))}] = true
						get(p.id).iframes[PageLink{Target: targetID, Action: stepRef}] = true
					}
				case "popup_in":
					if strings.HasPrefix(targetID, "feature.popups.") {
						get(targetID).entry[PageEntry{View: p.id, Action: stepRef, Value: pageParamSignature(target.doc, stepInputIDs(step))}] = true
						get(p.id).popups[PageLink{Target: targetID, Action: stepRef}] = true
					}
				case "page_out":
					if strings.HasPrefix(targetID, "feature.pages.") && targetID == p.id {
						get(targetID).exit[PageExit{Action: stepRef, Value: pageReturnSignature(target.doc, stepOutputIDs(step))}] = true
					}
				case "iframe_out", "popup_out":
					// iframe/popup 不记录关闭动作；*_out 仍由 checker 校验目标与 output。
				}
			}
		}
	}
	if index := indexPageID(root, routes); index != "" && docs[index] != nil {
		get(index).entry[PageEntry{Action: "index"}] = true
		get(index).exit[PageExit{Action: "index"}] = true
	}
	if notFound, _ := routes["not_found"].(string); notFound != "" && docs[notFound] != nil {
		get(notFound).entry[PageEntry{Action: "*"}] = true
	}
	// iframe 的入边来自所有宿主 view 的 page_widget 引用（iframe_in 已在上方
	// 按宿主 view 记录）；多个宿主、多次嵌入都只记录引用关系与 params 签名。
	for parentID, parent := range docs {
		hostInfo, _ := asMap(parent.doc["info"])
		hostSources, _ := asMap(parent.doc["sources"])
		for _, embedding := range embeddedIframes(parent.doc["ui"]) {
			target := docs[embedding.Ref]
			if target == nil || !strings.HasPrefix(target.id, "feature.iframes.") {
				continue
			}
			targetInfo, _ := asMap(target.doc["info"])
			match := check.MatchFeatureIframeBind(hostInfo, hostSources, targetInfo, embedding.Bind)
			get(target.id).entry[PageEntry{View: parentID, Value: match.Signature}] = true
		}
	}
	out := map[string]PageRefs{}
	for id := range docs {
		s := get(id)
		family := strings.SplitN(id, ".", 3)[1]
		out[id] = PageRefs{
			Family:  family,
			Entry:   pageEntriesFromSet(s.entry),
			Exit:    pageExitsFromSet(s.exit),
			Pages:   pageLinksFromSet(s.pages),
			Iframes: pageLinksFromSet(s.iframes),
			Popups:  pageLinksFromSet(s.popups),
		}
	}
	return out, files, nil
}

func embeddedIframes(raw any) []graphIframeEmbedding {
	var out []graphIframeEmbedding
	var walk func(any)
	walk = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			if ref, _ := typed["widget"].(string); strings.HasPrefix(ref, "feature.iframes.") {
				out = append(out, graphIframeEmbedding{Ref: ref, Bind: stringList(typed["bind"])})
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

func pageEntriesFromSet(set map[PageEntry]bool) []PageEntry {
	out := make([]PageEntry, 0, len(set))
	for ref := range set {
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].View != out[j].View {
			return out[i].View < out[j].View
		}
		if out[i].Action != out[j].Action {
			return out[i].Action < out[j].Action
		}
		return out[i].Value < out[j].Value
	})
	return out
}

func pageExitsFromSet(set map[PageExit]bool) []PageExit {
	out := make([]PageExit, 0, len(set))
	for ref := range set {
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Action != out[j].Action {
			return out[i].Action < out[j].Action
		}
		return out[i].Value < out[j].Value
	})
	return out
}

func pageLinksFromSet(set map[PageLink]bool) []PageLink {
	out := make([]PageLink, 0, len(set))
	for ref := range set {
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Target != out[j].Target {
			return out[i].Target < out[j].Target
		}
		return out[i].Action < out[j].Action
	})
	return out
}

func samePageEntries(a, b []PageEntry) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[PageEntry]bool{}
	for _, item := range a {
		seen[item] = true
	}
	for _, item := range b {
		if !seen[item] {
			return false
		}
	}
	return true
}

func samePageExits(a, b []PageExit) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[PageExit]bool{}
	for _, item := range a {
		seen[item] = true
	}
	for _, item := range b {
		if !seen[item] {
			return false
		}
	}
	return true
}

func samePageLinks(a, b []PageLink) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[PageLink]bool{}
	for _, item := range a {
		seen[item] = true
	}
	for _, item := range b {
		if !seen[item] {
			return false
		}
	}
	return true
}

func normalizedPageFamily(family string) string {
	if family == "" {
		return "pages"
	}
	return family
}

func samePageRefs(a, b PageRefs) bool {
	return normalizedPageFamily(a.Family) == normalizedPageFamily(b.Family) &&
		samePageEntries(a.Entry, b.Entry) && samePageExits(a.Exit, b.Exit) &&
		samePageLinks(a.Pages, b.Pages) && samePageLinks(a.Iframes, b.Iframes) && samePageLinks(a.Popups, b.Popups)
}

func formatPageEntries(entries []PageEntry) string {
	out := make([]string, 0, len(entries))
	for _, item := range entries {
		v := item.Value
		if v == "" {
			v = "-"
		}
		out = append(out, strings.Join([]string{item.View, item.Action, v}, "/"))
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func formatPageExits(exits []PageExit) string {
	out := make([]string, 0, len(exits))
	for _, item := range exits {
		v := item.Value
		if v == "" {
			v = "-"
		}
		out = append(out, item.Action+":"+v)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func formatPageLinks(links []PageLink) string {
	out := make([]string, 0, len(links))
	for _, item := range links {
		out = append(out, item.Target+":"+item.Action)
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func formatPageRefs(refs PageRefs) string {
	return fmt.Sprintf("[entry=%s exit=%s pages=%s iframes=%s popups=%s]",
		formatPageEntries(refs.Entry), formatPageExits(refs.Exit),
		formatPageLinks(refs.Pages), formatPageLinks(refs.Iframes), formatPageLinks(refs.Popups))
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
	id, _ := doc["id"].(string)
	family := "pages"
	if parts := strings.SplitN(id, ".", 3); len(parts) == 3 {
		family = parts[1]
	}
	expectedKeys := map[string]bool{"entry": true, "pages": true, "iframes": true, "popups": true}
	if family == "pages" {
		expectedKeys["exit"] = true
	}
	if len(refsMap) != len(expectedKeys) {
		return PageRefs{}, false
	}
	for key := range expectedKeys {
		if _, exists := refsMap[key]; !exists {
			return PageRefs{}, false
		}
	}
	out := PageRefs{Family: family}
	for _, item := range asList(refsMap["entry"]) {
		m, _ := asMap(item)
		switch family {
		case "iframes":
			out.Entry = append(out.Entry, PageEntry{View: stringValue(m["view"]), Value: stringValue(m["value"])})
		case "popups":
			out.Entry = append(out.Entry, PageEntry{View: stringValue(m["view"]), Action: stringValue(m["action"]), Value: stringValue(m["value"])})
		default:
			out.Entry = append(out.Entry, PageEntry{Action: stringValue(m["action"]), Value: stringValue(m["value"])})
		}
	}
	for _, item := range asList(refsMap["exit"]) {
		m, _ := asMap(item)
		out.Exit = append(out.Exit, PageExit{Action: stringValue(m["action"]), Value: stringValue(m["value"])})
	}
	parseLink := func(key string) []PageLink {
		var links []PageLink
		for _, item := range asList(refsMap[key]) {
			m, _ := asMap(item)
			links = append(links, PageLink{Target: stringValue(m["target"]), Action: stringValue(m["action"])})
		}
		return links
	}
	out.Pages = parseLink("pages")
	out.Iframes = parseLink("iframes")
	out.Popups = parseLink("popups")
	return out, true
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
	if ok && samePageRefs(cur, refs) {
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
	family := normalizedPageFamily(refs.Family)
	lines := []string{"  routes:"}
	switch family {
	case "iframes":
		lines = append(lines, renderIframeEntries(refs.Entry)...)
	case "popups":
		lines = append(lines, renderPopupEntries(refs.Entry)...)
	default:
		lines = append(lines, renderPageEntries(refs.Entry)...)
		lines = append(lines, renderPageExits(refs.Exit)...)
	}
	lines = append(lines, renderPageLinks("    pages", refs.Pages)...)
	lines = append(lines, renderPageLinks("    iframes", refs.Iframes)...)
	lines = append(lines, renderPageLinks("    popups", refs.Popups)...)
	return lines
}

func renderPageEntries(entries []PageEntry) []string {
	if len(entries) == 0 {
		return []string{"    entry: [ ]"}
	}
	lines := []string{"    entry:"}
	for _, entry := range entries {
		v := ""
		if entry.Value != "" {
			v = ", value: " + entry.Value
		}
		action := entry.Action
		if action == "*" {
			action = `"*"`
		}
		lines = append(lines, fmt.Sprintf("      - { action: %s%s }", action, v))
	}
	return lines
}

func renderIframeEntries(entries []PageEntry) []string {
	if len(entries) == 0 {
		return []string{"    entry: [ ]"}
	}
	lines := []string{"    entry:"}
	for _, entry := range entries {
		v := ""
		if entry.Value != "" {
			v = ", value: " + entry.Value
		}
		lines = append(lines, fmt.Sprintf("      - { view: %s%s }", entry.View, v))
	}
	return lines
}

func renderPopupEntries(entries []PageEntry) []string {
	if len(entries) == 0 {
		return []string{"    entry: [ ]"}
	}
	lines := []string{"    entry:"}
	for _, entry := range entries {
		v := ""
		if entry.Value != "" {
			v = ", value: " + entry.Value
		}
		lines = append(lines, fmt.Sprintf("      - { view: %s, action: %s%s }", entry.View, entry.Action, v))
	}
	return lines
}

func renderPageExits(exits []PageExit) []string {
	if len(exits) == 0 {
		return []string{"    exit: [ ]"}
	}
	lines := []string{"    exit:"}
	for _, exit := range exits {
		v := ""
		if exit.Value != "" {
			v = ", value: " + exit.Value
		}
		action := exit.Action
		if action == "*" {
			action = `"*"`
		}
		lines = append(lines, fmt.Sprintf("      - { action: %s%s }", action, v))
	}
	return lines
}

func renderPageLinks(header string, links []PageLink) []string {
	if len(links) == 0 {
		return []string{header + ": [ ]"}
	}
	lines := []string{header + ":"}
	for _, link := range links {
		lines = append(lines, fmt.Sprintf("      - { target: %s, action: %s }", link.Target, link.Action))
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
