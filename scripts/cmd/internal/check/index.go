// index.go 校验 contracts/index.yaml：按 contracts 目录树组织的索引与关键关联。
package check

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const indexDirDescKey = "$desc"

var (
	indexTopLevelKeys = map[string]bool{"entries": true}
	indexLeafKeys     = map[string]bool{"id": true, "desc": true, "meta": true, "gen": true, "test": true, "impl": true}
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
	impl string
}

type indexState struct {
	entries      map[string]any
	nodeKinds    map[string]bool // keyPath -> true=dir, false=leaf
	nodeDisplay  map[string]string
	usedFiles    map[string]bool
	usedDirs     map[string]bool
	contracts    []indexContractLeaf
	templates    []indexTemplateLeaf
	seenIDs      map[string]string
	templatesIDs map[string]bool
}

// checkIndex 校验目录树结构、文件覆盖、ID/模板/impl 双向关联以及 gen/test 引用。
func (c *Checker) checkIndex() {
	rel := "contracts/index.yaml"
	doc, err := c.loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	for key := range doc {
		if !indexTopLevelKeys[key] {
			c.rulef("schema.unknown-field", "%s: unknown top-level field %q", rel, key)
		}
	}
	rawEntries, ok := asMap(doc["entries"])
	if !ok || len(rawEntries) == 0 {
		c.rulef("schema.required", "%s: entries must be a non-empty mapping", rel)
		return
	}
	st := &indexState{
		entries:      rawEntries,
		nodeKinds:    map[string]bool{},
		nodeDisplay:  map[string]string{},
		usedFiles:    map[string]bool{},
		usedDirs:     map[string]bool{},
		seenIDs:      map[string]string{},
		templatesIDs: map[string]bool{},
	}
	c.walkIndexDir("", "", "entries", rawEntries, true, st)
	c.checkIndexAssociations(st)
	c.checkIndexCoverage(st)
}

func (c *Checker) walkIndexDir(parentRel, parentKey, parentDisplay string, raw map[string]any, isRoot bool, st *indexState) {
	rel := "contracts/index.yaml"
	if desc, ok := raw[indexDirDescKey]; ok {
		if _, ok := desc.(string); !ok || strings.TrimSpace(desc.(string)) == "" {
			c.rulef("schema.required", "%s: %s must be a non-empty string", rel, joinIndexDisplay(parentDisplay, indexDirDescKey))
		}
	} else if !isRoot {
		c.rulef("schema.required", "%s: %s is required", rel, joinIndexDisplay(parentDisplay, indexDirDescKey))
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
				c.rulef("schema.unique", "%s: duplicate entry %s", rel, display)
			}
			st.nodeKinds[keyPath] = true
			st.nodeDisplay[keyPath] = display
			st.usedDirs[filepath.ToSlash(childRel)] = true
			c.walkIndexDir(childRel, keyPath, display, entry, false, st)
		case len(files) == 1:
			fileRel := filepath.ToSlash(files[0])
			keyPath := joinIndexKey(parentKey, key)
			if _, ok := st.nodeKinds[keyPath]; ok {
				c.rulef("schema.unique", "%s: duplicate entry %s", rel, display)
			}
			st.nodeKinds[keyPath] = false
			st.nodeDisplay[keyPath] = display
			st.usedFiles[fileRel] = true
			c.checkIndexLeaf(fileRel, keyPath, display, entry, st)
		case len(files) > 1:
			c.rulef("schema.ref", "%s: %s resolves to multiple files %v", rel, display, files)
		default:
			c.rulef("schema.ref", "%s: %s path missing for %q", rel, display, key)
		}
	}
}

func (c *Checker) checkIndexLeaf(fileRel, keyPath, where string, node map[string]any, st *indexState) {
	rel := "contracts/index.yaml"
	unknown := func(key string) {
		c.rulef("schema.unknown-field", "%s: %s has unknown field %q", rel, where, key)
	}
	for key := range node {
		if !indexLeafKeys[key] {
			unknown(key)
		}
	}
	desc, _ := node["desc"].(string)
	if strings.TrimSpace(desc) == "" {
		c.rulef("schema.required", "%s: %s desc must be a non-empty string", rel, where)
	}
	isYAML := strings.HasSuffix(fileRel, ".yaml") || strings.HasSuffix(fileRel, ".yml")
	isDoc := fileRel == "index.yaml" || !isYAML
	isMeta := strings.HasPrefix(fileRel, "_meta/")
	if !isDoc && !isMeta {
		for _, key := range []string{"impl"} {
			if _, ok := node[key]; ok {
				c.rulef("schema.unknown-field", "%s: %s field %q is only for _meta templates", rel, where, key)
			}
		}
	}
	if isDoc {
		for _, key := range []string{"id", "meta", "gen", "test", "impl"} {
			if _, ok := node[key]; ok {
				c.rulef("schema.unknown-field", "%s: %s field %q is not allowed for documentation entries", rel, where, key)
			}
		}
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
			c.rulef("schema.required", "%s: %s missing id (file id is %s)", rel, where, fileID)
		} else if id != fileID {
			c.rulef("schema.ref", "%s: %s id %s does not match file id %s", rel, where, id, fileID)
		}
	} else {
		c.rulef("schema.required", "%s: %s file has no top-level id", rel, where)
		if id != "" {
			c.rulef("schema.ref", "%s: %s declares id %s but file has no top-level id", rel, where, id)
		}
	}
	if id != "" {
		if prev, ok := st.seenIDs[id]; ok {
			c.rulef("schema.unique", "%s: duplicate id %s (%s / %s)", rel, id, prev, fileRel)
		} else {
			st.seenIDs[id] = fileRel
		}
	}

	if isMeta {
		for _, key := range []string{"meta", "gen", "test"} {
			if _, ok := node[key]; ok {
				c.rulef("schema.unknown-field", "%s: %s field %q is not allowed for _meta templates", rel, where, key)
			}
		}
		impl, _ := node["impl"].(string)
		if rawImpl, ok := node["impl"]; ok {
			if s, ok := rawImpl.(string); !ok || strings.TrimSpace(s) == "" {
				c.rulef("schema.required", "%s: %s impl must be a non-empty string when present", rel, where)
			}
		}
		if impl != strings.TrimSpace(impl) {
			c.rulef("schema.pattern", "%s: %s impl must be a trimmed string", rel, where)
		}
		st.templates = append(st.templates, indexTemplateLeaf{id: id, impl: impl})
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
		c.rulef("schema.required", "%s: %s meta must be a non-empty template id", rel, where)
	} else {
		st.contracts = append(st.contracts, leaf)
	}
}

// checkIndexRefList 校验 gen/test 列表；列表存在但为空也报错，省略表示该类型没有此类证据。
func (c *Checker) checkIndexRefList(node map[string]any, key, where string) []string {
	rel := "contracts/index.yaml"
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
	rel := "contracts/index.yaml"
	byMeta := map[string][]indexContractLeaf{}
	byKeyPath := map[string]indexContractLeaf{}
	for _, leaf := range st.contracts {
		byKeyPath[leaf.keyPath] = leaf
	}
	for _, leaf := range st.contracts {
		if !st.templatesIDs[leaf.meta] {
			c.rulef("schema.ref", "%s: %s meta points to unknown template %s", rel, leaf.file, leaf.meta)
			continue
		}
		byMeta[leaf.meta] = append(byMeta[leaf.meta], leaf)
	}
	for _, tpl := range st.templates {
		if tpl.id == "" {
			continue
		}
		declared := map[string]bool{}
		if tpl.impl != "" {
			kind, ok := st.nodeKinds[tpl.impl]
			if !ok {
				c.rulef("schema.ref", "%s: template %s impl %q is not an entries node", rel, tpl.id, tpl.impl)
			} else if kind {
				prefix := tpl.impl + "."
				for _, leaf := range st.contracts {
					if strings.HasPrefix(leaf.keyPath, prefix) {
						declared[leaf.keyPath] = true
					}
				}
			} else if leaf, ok := byKeyPath[tpl.impl]; ok {
				declared[leaf.keyPath] = true
			} else {
				c.rulef("schema.ref", "%s: template %s impl %q is not a contract leaf", rel, tpl.id, tpl.impl)
			}
		}
		expected := map[string]bool{}
		for _, leaf := range byMeta[tpl.id] {
			expected[leaf.keyPath] = true
		}
		for key := range expected {
			if !declared[key] {
				c.rulef("schema.ref", "%s: template %s impl %q does not cover %s", rel, tpl.id, tpl.impl, st.indexDisplay(key))
			}
		}
		for key := range declared {
			if !expected[key] {
				c.rulef("schema.ref", "%s: template %s impl %q covers %s whose meta is not %s", rel, tpl.id, tpl.impl, st.indexDisplay(key), tpl.id)
			}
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
	rel := "contracts/index.yaml"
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
		c.rulef("schema.index", "%s: missing entry for %s", rel, path)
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
		return "entries"
	}
	return "entries." + keyPath
}

func orderedIndexKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
