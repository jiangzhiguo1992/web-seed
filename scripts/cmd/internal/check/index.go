// index.go 校验 contracts/index.yaml：按 contracts 目录树组织的索引、apps 全量目录文件清单与关键关联。
package check

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	indexRel        = "contracts/index.yaml"
	indexDirDescKey = "$desc"
)

type indexContractLeaf struct {
	file    string
	keyPath string
	id      string
	meta    string
	gen     []string
	test    []string
}

type indexTemplateLeaf struct {
	id   string
	apps []string
}

type indexState struct {
	contracts      map[string]any
	nodeKinds      map[string]bool // keyPath -> true=dir, false=leaf
	nodeDisplay    map[string]string
	usedFiles      map[string]bool
	usedDirs       map[string]bool
	contractLeaves []indexContractLeaf
	templates      []indexTemplateLeaf
	seenIDs        map[string]string
	templatesIDs   map[string]bool
}

// checkIndex 校验目录树结构、文件覆盖、ID/模板/impl 双向关联、gen/test 引用与 apps 全量清单。
func (c *Checker) checkIndex() {
	schema, err := c.loadSchemaByType("index")
	if err != nil {
		c.rulef("schema.load", "%s: load meta.index schema: %v", indexRel, err)
		return
	}
	c.checkRules(schema)

	doc, err := c.loadYAML(filepath.Join(c.root, indexRel))
	if err != nil {
		c.rulef("schema.load", "%s: %v", indexRel, err)
		return
	}
	allowed := map[string]bool{}
	for _, field := range schema.Fields {
		allowed[field.Name] = true
	}
	for key := range doc {
		if !allowed[key] {
			c.rulef("schema.unknown-field", "%s: unknown top-level field %q", indexRel, key)
		}
	}
	c.validateIndexHeader(schema, doc)

	rawContracts, contractsOK := asMap(doc["contracts"])
	if !contractsOK || len(rawContracts) == 0 {
		c.rulef("index-contracts-tree", "%s: contracts must be a non-empty mapping", indexRel)
	}
	rawApps, appsOK := asMap(doc["apps"])
	if !appsOK || len(rawApps) == 0 {
		c.rulef("index-apps-tree", "%s: apps must be a non-empty mapping", indexRel)
	}
	if !contractsOK || len(rawContracts) == 0 {
		return
	}

	st := &indexState{
		contracts:    rawContracts,
		nodeKinds:    map[string]bool{},
		nodeDisplay:  map[string]string{},
		usedFiles:    map[string]bool{},
		usedDirs:     map[string]bool{},
		seenIDs:      map[string]string{},
		templatesIDs: map[string]bool{},
	}
	c.walkIndexDir("", "", "contracts", rawContracts, true, st, schema)
	c.checkIndexAssociations(st)
	c.checkIndexCoverage(st)
	if appsOK && len(rawApps) > 0 {
		c.checkIndexApps(rawApps, st, schema)
	}
}

// validateIndexHeader 只校验 _meta/index.yaml 声明的顶层文件头，目录树字段由专门遍历校验。
func (c *Checker) validateIndexHeader(schema *Schema, doc map[string]any) {
	headerKeys := map[string]bool{"id": true, "summary": true, "do_not": true}
	headerDoc := map[string]any{}
	var fields []Field
	for _, field := range schema.Fields {
		if !headerKeys[field.Name] {
			continue
		}
		fields = append(fields, field)
		if value, ok := doc[field.Name]; ok {
			headerDoc[field.Name] = value
		}
	}
	c.validateDoc(headerDoc, fields, indexRel)
}

func (c *Checker) walkIndexDir(parentRel, parentKey, parentDisplay string, raw map[string]any, isRoot bool, st *indexState, schema *Schema) {
	rel := indexRel
	if desc, ok := raw[indexDirDescKey]; ok {
		if _, ok := desc.(string); !ok || strings.TrimSpace(desc.(string)) == "" {
			c.rulef("index-contracts-tree", "%s: %s must be a non-empty string", rel, joinIndexDisplay(parentDisplay, indexDirDescKey))
		}
	} else if !isRoot {
		c.rulef("index-contracts-tree", "%s: %s is required", rel, joinIndexDisplay(parentDisplay, indexDirDescKey))
	}
	dirEntries, err := os.ReadDir(filepath.Join(c.root, "contracts", parentRel))
	if err != nil {
		c.rulef("schema.load", "%s: read contracts/%s: %v", rel, filepath.ToSlash(parentRel), err)
		return
	}
	dirs := map[string]bool{}
	filesByStem := map[string][]string{}
	for _, entry := range dirEntries {
		name := entry.Name()
		if entry.IsDir() {
			dirs[name] = true
			continue
		}
		if strings.HasPrefix(name, ".") {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		filesByStem[stem] = append(filesByStem[stem], filepath.ToSlash(filepath.Join(parentRel, name)))
	}
	keys := orderedIndexKeys(raw)
	for _, key := range keys {
		if key == indexDirDescKey {
			continue
		}
		display := joinIndexDisplay(parentDisplay, key)
		if strings.HasPrefix(key, "$") {
			c.rulef("schema.unknown-field", "%s: %s has unknown directory field %q", rel, parentDisplay, key)
			continue
		}
		if strings.HasPrefix(key, ".") {
			c.rulef("schema.pattern", "%s: %s must not name a hidden file or directory", rel, display)
			continue
		}
		if key == "" || strings.TrimSpace(key) != key || strings.ContainsAny(key, `/\`) {
			c.rulef("schema.pattern", "%s: %s has invalid entry key %q", rel, display, key)
			continue
		}
		value := raw[key]
		entry, ok := asMap(value)
		if !ok {
			c.rulef("schema.type", "%s: %s must be a mapping", rel, display)
			continue
		}
		childRel := filepath.Join(parentRel, key)
		isDir := dirs[key]
		files := filesByStem[key]
		if strings.Contains(key, ".") && (parentKey != "_meta" || isDir) {
			c.rulef("schema.pattern", "%s: %s dotted key is only allowed for _meta files", rel, display)
			continue
		}
		if isDir && parentKey == "_meta" {
			c.rulef("schema.pattern", "%s: %s nested directory is not allowed under _meta", rel, display)
			continue
		}
		if isDir && len(files) > 0 {
			c.rulef("schema.ref", "%s: %s resolves to both a directory and a file", rel, display)
			continue
		}
		switch {
		case isDir:
			keyPath := joinIndexKey(parentKey, key)
			if _, ok := st.nodeKinds[keyPath]; ok {
				c.rulef("index-contracts-tree", "%s: duplicate entry %s", rel, display)
			}
			st.nodeKinds[keyPath] = true
			st.nodeDisplay[keyPath] = display
			st.usedDirs[filepath.ToSlash(childRel)] = true
			c.walkIndexDir(childRel, keyPath, display, entry, false, st, schema)
		case len(files) == 1:
			fileRel := filepath.ToSlash(files[0])
			keyPath := joinIndexKey(parentKey, key)
			if _, ok := st.nodeKinds[keyPath]; ok {
				c.rulef("index-contracts-tree", "%s: duplicate entry %s", rel, display)
			}
			st.nodeKinds[keyPath] = false
			st.nodeDisplay[keyPath] = display
			st.usedFiles[fileRel] = true
			c.checkIndexLeaf(fileRel, keyPath, display, entry, st, schema)
		case len(files) > 1:
			c.rulef("index-contracts-tree", "%s: %s resolves to multiple files %v", rel, display, files)
		default:
			c.rulef("index-contracts-tree", "%s: %s path missing for %q", rel, display, key)
		}
	}
}

func (c *Checker) checkIndexLeaf(fileRel, keyPath, where string, node map[string]any, st *indexState, schema *Schema) {
	rel := indexRel
	isYAML := strings.HasSuffix(fileRel, ".yaml") || strings.HasSuffix(fileRel, ".yml")
	isDoc := !isYAML
	isMeta := strings.HasPrefix(fileRel, "_meta/")
	nodeType := "contract_leaf"
	if isDoc {
		nodeType = "doc_leaf"
	} else if isMeta {
		nodeType = "meta_leaf"
	}
	fields := schema.Nodes[nodeType]
	if len(fields) == 0 {
		c.rulef("schema.load", "%s: _meta/index.yaml nodes.%s is required", rel, nodeType)
		return
	}
	c.validateDoc(node, fields, where)
	desc, _ := node["desc"].(string)
	if strings.TrimSpace(desc) == "" {
		c.rulef("index-contracts-tree", "%s: %s desc must be a non-empty string", rel, where)
	}
	if isDoc {
		return
	}
	fileID := ""
	if isYAML {
		doc, err := c.loadYAML(filepath.Join(c.root, "contracts", fileRel))
		if err != nil {
			c.rulef("schema.load", "%s: load contracts/%s: %v", rel, fileRel, err)
			return
		}
		fileID, _ = doc["id"].(string)
	}
	id, _ := node["id"].(string)
	if fileID != "" {
		if id == "" {
			c.rulef("index-contracts-tree", "%s: %s missing id (file id is %s)", rel, where, fileID)
		} else if id != fileID {
			c.rulef("index-contracts-tree", "%s: %s id %s does not match file id %s", rel, where, id, fileID)
		}
	} else {
		c.rulef("index-contracts-tree", "%s: %s file has no top-level id", rel, where)
		if id != "" {
			c.rulef("index-contracts-tree", "%s: %s declares id %s but file has no top-level id", rel, where, id)
		}
	}
	if id != "" {
		if prev, ok := st.seenIDs[id]; ok {
			c.rulef("index-contracts-tree", "%s: duplicate id %s (%s / %s)", rel, id, prev, fileRel)
		} else {
			st.seenIDs[id] = fileRel
		}
	}
	if isMeta {
		st.templates = append(st.templates, indexTemplateLeaf{id: id, apps: indexStringList(node["apps"])})
		if id != "" {
			st.templatesIDs[id] = true
		}
		return
	}
	meta, _ := node["meta"].(string)
	leaf := indexContractLeaf{file: fileRel, keyPath: keyPath, id: id, meta: meta}
	leaf.gen = c.checkIndexRefList(node, "gen", where)
	leaf.test = c.checkIndexRefList(node, "test", where)
	if strings.TrimSpace(meta) == "" {
		c.rulef("index-contracts-tree", "%s: %s meta must be a non-empty template id", rel, where)
	} else {
		st.contractLeaves = append(st.contractLeaves, leaf)
	}
}

func indexStringList(raw any) []string {
	out := []string{}
	for _, item := range asList(raw) {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// checkIndexRefList 校验 gen/test 列表；列表存在但为空也报错，省略表示该类型没有此类证据。
func (c *Checker) checkIndexRefList(node map[string]any, key, where string) []string {
	rel := indexRel
	raw, ok := node[key]
	if !ok {
		return nil
	}
	c.checkStringList(raw, rel, where+"."+key, false)
	list := asList(raw)
	if len(list) == 0 {
		c.rulef("schema.len", "%s: %s.%s must not be empty when present", rel, where, key)
	}
	out := make([]string, 0, len(list))
	checkTestFiles := false
	if _, err := os.Stat(filepath.Join(c.root, "scripts/cmd/internal/check")); err == nil {
		checkTestFiles = true
	}
	targets := makeTargets(filepath.Join(c.root, "Makefile"))
	for i, item := range list {
		s, _ := item.(string)
		out = append(out, s)
		switch key {
		case "gen":
			fields := strings.Fields(s)
			if len(fields) < 2 || fields[0] != "make" {
				c.rulef("schema.pattern", "%s: %s.gen[%d] must be a make command", rel, where, i)
				continue
			}
			if len(targets) > 0 && !targets[fields[1]] {
				c.rulef("schema.ref", "%s: %s.gen[%d] target %q is not in Makefile", rel, where, i, fields[1])
			}
		case "test":
			if !strings.HasSuffix(s, "_test.go") {
				c.rulef("schema.pattern", "%s: %s.test[%d] must be a Go _test.go file", rel, where, i)
				continue
			}
			if checkTestFiles {
				if _, err := os.Stat(filepath.Join(c.root, s)); err != nil {
					c.rulef("schema.ref", "%s: %s.test[%d] file %s does not exist", rel, where, i, s)
				}
			}
		}
	}
	return out
}

func (c *Checker) checkIndexAssociations(st *indexState) {
	rel := indexRel
	for _, leaf := range st.contractLeaves {
		if !st.templatesIDs[leaf.meta] {
			c.rulef("index-contracts-tree", "%s: %s meta points to unknown template %s", rel, leaf.file, leaf.meta)
		}
	}
}

func (st *indexState) indexDisplay(keyPath string) string {
	if display := st.nodeDisplay[keyPath]; display != "" {
		return display
	}
	return indexWhere(keyPath)
}

func (c *Checker) checkIndexCoverage(st *indexState) {
	rel := indexRel
	var missing []string
	err := filepath.WalkDir(filepath.Join(c.root, "contracts"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == filepath.Join(c.root, "contracts") {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		relPath, err := filepath.Rel(filepath.Join(c.root, "contracts"), path)
		if err != nil {
			return err
		}
		relPath = filepath.ToSlash(relPath)
		if entry.IsDir() {
			if !st.usedDirs[relPath] {
				missing = append(missing, relPath+"/")
			}
		} else if !st.usedFiles[relPath] {
			missing = append(missing, relPath)
		}
		return nil
	})
	if err != nil {
		c.rulef("schema.load", "%s: walk contracts: %v", rel, err)
		return
	}
	sort.Strings(missing)
	for _, path := range missing {
		c.rulef("index-contracts-tree", "%s: missing entry for %s", rel, path)
	}
}

func joinIndexKey(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

func joinIndexDisplay(parent, key string) string {
	if key == indexDirDescKey {
		return parent + "." + key
	}
	if strings.ContainsAny(key, ".$[]\" /") {
		return parent + "[" + strconv.Quote(key) + "]"
	}
	return parent + "." + key
}

func indexWhere(keyPath string) string {
	if keyPath == "" {
		return "contracts"
	}
	return "contracts." + keyPath
}

func orderedIndexKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
