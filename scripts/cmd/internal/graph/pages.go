// pages.go 生成 feature.pages 的 info.routes 跨页引用索引。
//
// 入边来自 actions.steps 的 navigate/open_page（具体到 step），出边只来自 close_self；
// 手写内容由 gen-graph 覆盖，checker 与 gen-graph -check 负责双向对账。
package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// PageRef 是 info.routes 的一条引用；Target 是 step ID 或固定值 * / index，Value 是 params/returns 签名 key。
type PageRef struct {
	Target string
	Value  string
}

// PageRefs 是单个页面的跨页关系集合。
type PageRefs struct {
	Entry   []PageRef
	Exit    []PageRef
	Nav     []PageRef
	Overlay []PageRef
}

// computePageRefs 扫描 routes 与 pages，计算 info.routes。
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
	for _, route := range routeItemsWithClient(root, routes) {
		id, _ := route.Item["id"].(string)
		page, _ := route.Item["page"].(string)
		if id == "" || page == "" {
			continue
		}
		routeToPage["feature.routes."+route.Client+"."+id] = page
	}

	type pageDoc struct {
		id   string
		file string
		doc  map[string]any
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
		pages[id] = &pageDoc{id: id, file: rel(root, f), doc: doc}
		files[id] = rel(root, f)
	}

	type pageSets struct {
		entry   map[string]bool
		exit    map[string]bool
		nav     map[string]bool
		overlay map[string]bool
	}
	sets := map[string]*pageSets{}
	setFor := func(id string) *pageSets {
		if sets[id] == nil {
			sets[id] = &pageSets{entry: map[string]bool{}, exit: map[string]bool{}, nav: map[string]bool{}, overlay: map[string]bool{}}
		}
		return sets[id]
	}
	addEntry := func(target, from, value string) {
		if target == "" || from == "" {
			return
		}
		setFor(target).entry[from+"\x00"+value] = true
	}
	addExit := func(from, action, value string) {
		if from == "" || action == "" {
			return
		}
		setFor(from).exit[action+"\x00"+value] = true
	}
	addEffect := func(from, action, target, kind string) {
		if from == "" || action == "" || target == "" {
			return
		}
		set := setFor(from).nav
		if kind == "overlay" {
			set = setFor(from).overlay
		}
		set[target+"\x00"+action] = true
	}

	for _, page := range pages {
		actions, _ := asMap(page.doc["actions"])
		for actionName, rawAction := range actions {
			action, _ := asMap(rawAction)
			from := page.id + ".actions." + actionName
			for _, rawStep := range asList(action["steps"]) {
				step, _ := asMap(rawStep)
				if kind, _ := step["kind"].(string); kind != "views" {
					continue
				}
				view, _ := asMap(step["views"])
				viewKind, _ := view["kind"].(string)
				targetID, _ := view["target"].(string)
				switch viewKind {
				case "navigate":
					if target := routeToPage[targetID]; target != "" {
						if targetPage := pages[target]; targetPage != nil {
							if stepID, _ := step["id"].(string); stepID != "" {
								addEntry(target, from+".steps."+stepID, pageParamSignature(targetPage.doc, stepInputIDs(step)))
								addEffect(page.id, from+".steps."+stepID, targetID, "nav")
							}
						}
					}
				case "open_page":
					if targetID != "" {
						if targetPage := pages[targetID]; targetPage != nil {
							if stepID, _ := step["id"].(string); stepID != "" {
								addEntry(targetID, from+".steps."+stepID, pageParamSignature(targetPage.doc, stepInputIDs(step)))
								addEffect(page.id, from+".steps."+stepID, targetID, "overlay")
							}
						}
					}
				}
			}
		}
	}

	// 出边只记录 close_self：关闭本页并返回上一页，不包含 navigate/close_page。
	for _, page := range pages {
		actions, _ := asMap(page.doc["actions"])
		for actionName, rawAction := range actions {
			action, _ := asMap(rawAction)
			from := page.id + ".actions." + actionName
			for _, rawStep := range asList(action["steps"]) {
				step, _ := asMap(rawStep)
				if kind, _ := step["kind"].(string); kind != "views" {
					continue
				}
				view, _ := asMap(step["views"])
				if viewKind, _ := view["kind"].(string); viewKind != "close_self" {
					continue
				}
				stepID, _ := step["id"].(string)
				if stepID == "" {
					continue
				}
				addExit(page.id, from+".steps."+stepID, pageReturnSignature(page.doc, stepOutputIDs(step)))
			}
		}
	}

	if index := indexPageID(root, routes); index != "" && pages[index] != nil {
		addEntry(index, "index", "")
		addExit(index, "index", "")
	}
	if notFound, _ := routes["not_found"].(string); notFound != "" && pages[notFound] != nil {
		addEntry(notFound, "*", "")
	}

	out := map[string]PageRefs{}
	for id := range pages {
		entry := pageRefsFromSet(setFor(id).entry)
		exit := pageRefsFromSet(setFor(id).exit)
		if pageDeclaresIndex(pages[id].doc, "entry") && !hasPageRef(entry, "index") {
			entry = append(entry, PageRef{Target: "index"})
		}
		if pageDeclaresIndex(pages[id].doc, "exit") && !hasPageRef(exit, "index") {
			exit = append(exit, PageRef{Target: "index"})
		}
		out[id] = PageRefs{
			Entry:   entry,
			Exit:    exit,
			Nav:     pageRefsFromSet(setFor(id).nav),
			Overlay: pageRefsFromSet(setFor(id).overlay),
		}
	}
	return out, files, nil
}

// indexPageID 从 routes.redirects 的 / 目标解析首页；首页 entry/exit 使用固定值 index。
func indexPageID(root string, routes map[string]any) string {
	targetPath := ""
	for _, raw := range asList(routes["redirects"]) {
		item, _ := asMap(raw)
		if from, _ := item["from"].(string); from != "/" {
			continue
		}
		targetPath, _ = item["to"].(string)
		break
	}
	if targetPath == "" {
		return ""
	}
	for _, route := range routeItemsWithClient(root, routes) {
		if path, _ := route.Item["path"].(string); path == targetPath {
			page, _ := route.Item["page"].(string)
			return page
		}
	}
	return ""
}

func pageRefsFromSet(set map[string]bool) []PageRef {
	refs := make([]PageRef, 0, len(set))
	for key := range set {
		parts := strings.SplitN(key, "\x00", 2)
		if len(parts) != 2 {
			continue
		}
		refs = append(refs, PageRef{Target: parts[0], Value: parts[1]})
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
	index := map[string]bool{}
	for _, ref := range a {
		index[ref.Target+"\x00"+ref.Value] = true
	}
	for _, ref := range b {
		if !index[ref.Target+"\x00"+ref.Value] {
			return false
		}
	}
	return true
}

func formatPageRefs(refs []PageRef) string {
	out := make([]string, len(refs))
	for i, ref := range refs {
		value := ref.Value
		if value == "" {
			value = "-"
		}
		out[i] = ref.Target + ":" + value
	}
	return "[" + strings.Join(out, ", ") + "]"
}

type graphRouteEntry struct {
	Client string
	Item   map[string]any
}

// routeItemsWithClient 展平 feature.routes 顶层 client 键下的路由条目；client 顺序固定。
func routeItemsWithClient(root string, doc map[string]any) []graphRouteEntry {
	known := map[string]bool{
		"id": true, "summary": true, "schema_version": true, "stability": true,
		"do_not": true, "redirects": true, "not_found": true,
	}
	if schema, _, err := contractspec.LoadSchemaByType(root, "feature.routes"); err == nil {
		known = map[string]bool{}
		for _, f := range schema.Fields {
			if !f.RootMap {
				known[f.Name] = true
			}
		}
	}
	keys := make([]string, 0, len(doc))
	for key := range doc {
		if !known[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var out []graphRouteEntry
	for _, key := range keys {
		for _, raw := range asList(doc[key]) {
			if item, _ := asMap(raw); item != nil {
				out = append(out, graphRouteEntry{Client: key, Item: item})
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
	parse := func(key, refKey string) []PageRef {
		var out []PageRef
		for _, item := range asList(refsMap[key]) {
			m, _ := asMap(item)
			target, _ := m[refKey].(string)
			value, _ := m["value"].(string)
			if target != "" {
				out = append(out, PageRef{Target: target, Value: value})
			}
		}
		return out
	}
	parseEffects := func(key string) []PageRef {
		var out []PageRef
		for _, item := range asList(refsMap[key]) {
			m, _ := asMap(item)
			target, _ := m["target"].(string)
			action, _ := m["action"].(string)
			if target != "" {
				out = append(out, PageRef{Target: target, Value: action})
			}
		}
		return out
	}
	return PageRefs{
		Entry:   parse("entry", "action"),
		Exit:    parse("exit", "action"),
		Nav:     parseEffects("nav"),
		Overlay: parseEffects("overlay"),
	}, true
}

func pageDeclaresIndex(doc map[string]any, key string) bool {
	routes, _ := doc["info"].(map[string]any)["routes"].(map[string]any)
	for _, raw := range asList(routes[key]) {
		item, _ := raw.(map[string]any)
		if item != nil && item["action"] == "index" {
			return true
		}
	}
	return false
}

func hasPageRef(refs []PageRef, target string) bool {
	for _, ref := range refs {
		if ref.Target == target {
			return true
		}
	}
	return false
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
	if cur, ok := pageRefsValue(doc); ok &&
		samePageRefs(cur.Entry, refs.Entry) && samePageRefs(cur.Exit, refs.Exit) &&
		samePageRefs(cur.Nav, refs.Nav) && samePageRefs(cur.Overlay, refs.Overlay) {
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
	_, infoEnd, info, ok := topLevelNode(root, "info", totalLines(src))
	if !ok || info.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("missing info mapping")
	}
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	start, end, found := mappingKeyRange(info, "routes", infoEnd)
	block := renderPageRefsBlock(refs)
	if found {
		return replaceLines(lines, start, end, block), nil
	}
	after := "summary"
	if _, _, ok := mappingKeyRange(info, "params", infoEnd); ok {
		after = "params"
	}
	if _, _, ok := mappingKeyRange(info, "returns", infoEnd); ok {
		after = "returns"
	}
	return insertLines(lines, mappingInsertLine(info, after, infoEnd), block), nil
}

func renderPageRefsBlock(refs PageRefs) []string {
	lines := []string{"  routes:"}
	lines = append(lines, renderPageRefList("    entry", "action", refs.Entry)...)
	lines = append(lines, renderPageRefList("    exit", "action", refs.Exit)...)
	lines = append(lines, renderPageRefList("    nav", "target", refs.Nav)...)
	lines = append(lines, renderPageRefList("    overlay", "target", refs.Overlay)...)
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
		target := ref.Target
		if target == "*" {
			target = `"*"`
		}
		if key == "target" {
			lines = append(lines, fmt.Sprintf("      - { action: %s, target: %s }", ref.Value, target))
			continue
		}
		lines = append(lines, fmt.Sprintf("      - { %s: %s%s }", key, target, value))
	}
	return lines
}

// stepInputIDs 返回 step.input 的 id 列表。
func stepInputIDs(step map[string]any) []string {
	var out []string
	for _, raw := range asList(step["input"]) {
		item, _ := asMap(raw)
		if id, _ := item["id"].(string); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// stepOutputIDs 返回 step.output 的 id 列表。
func stepOutputIDs(step map[string]any) []string {
	var out []string
	for _, raw := range asList(step["output"]) {
		item, _ := asMap(raw)
		if id, _ := item["id"].(string); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// pageParamSignature 按 input id 选择唯一 params 签名 key。
func pageParamSignature(doc map[string]any, ids []string) string {
	info, _ := asMap(doc["info"])
	signatures, _ := asMap(info["params"])
	return signatureByKeys(signatures, ids)
}

// pageReturnSignature 按 output id 选择唯一 returns 签名 key。
func pageReturnSignature(doc map[string]any, ids []string) string {
	info, _ := asMap(doc["info"])
	signatures, _ := asMap(info["returns"])
	return signatureByKeys(signatures, ids)
}

// signatureByKeys 返回唯一包含全部 id 的签名 key；0 或 1 个签名时直接使用。
func signatureByKeys(signatures map[string]any, ids []string) string {
	if len(signatures) == 0 {
		return ""
	}
	if len(ids) == 0 {
		for key, raw := range signatures {
			if len(asList(raw)) == 0 {
				return key
			}
		}
		return ""
	}
	have := map[string]bool{}
	for _, id := range ids {
		have[id] = true
	}
	if len(signatures) == 1 {
		if !keysContainAll(signatures, have) {
			return ""
		}
		for key := range signatures {
			return key
		}
	}
	var matches []string
	for key, raw := range signatures {
		params := map[string]bool{}
		for _, item := range asList(raw) {
			field, _ := asMap(item)
			if id, _ := field["id"].(string); id != "" {
				params[id] = true
			}
		}
		ok := true
		for id := range have {
			if !params[id] {
				ok = false
				break
			}
		}
		if ok {
			matches = append(matches, key)
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return ""
}

// keysContainAll 判断单签名是否覆盖全部 id。
func keysContainAll(signatures map[string]any, ids map[string]bool) bool {
	for _, raw := range signatures {
		params := map[string]bool{}
		for _, item := range asList(raw) {
			field, _ := asMap(item)
			if id, _ := field["id"].(string); id != "" {
				params[id] = true
			}
		}
		for id := range ids {
			if !params[id] {
				return false
			}
		}
		return true
	}
	return false
}
