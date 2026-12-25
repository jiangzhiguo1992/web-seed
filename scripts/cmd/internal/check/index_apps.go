// index_apps.go 校验 contracts/index.yaml 的 apps 全量目录文件树：
// 目录用 $props、文件用直接属性；覆盖真实 apps/、约束类别与契约/生成/测试关联。
package check

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type indexAppsState struct {
	declared map[string]string // apps 内路径 -> dir/file（按索引结构声明）
	ignored  map[string]string // apps 内路径 -> ignore
	fields   []Field           // 来自 _meta/index.yaml 的 nodes.app_props
}

// checkIndexApps 校验 apps 树的字段、契约引用、生成/测试证据与文件系统覆盖。
// 只复制 contracts 的夹具（skipCodeLayout）跳过文件系统存在性/覆盖检查，但仍校验树结构。
func (c *Checker) checkIndexApps(raw map[string]any, contracts *indexState, schema *Schema) {
	fields := schema.Nodes["app_props"]
	if len(fields) == 0 {
		c.rulef("schema.load", "%s: _meta/index.yaml nodes.app_props is required", indexRel)
		return
	}
	st := &indexAppsState{
		declared: map[string]string{},
		ignored:  map[string]string{},
		fields:   fields,
	}
	c.walkIndexApps("apps", "apps", raw, st, contracts)
	if c.skipCodeLayout {
		return
	}
	c.checkIndexAppsCoverage(st)
	c.checkIndexAppsGitIgnore(st)
}

func (c *Checker) walkIndexApps(parentRel, parentDisplay string, raw map[string]any, st *indexAppsState, contracts *indexState) {
	for _, key := range orderedIndexKeys(raw) {
		display := joinIndexDisplay(parentDisplay, key)
		if strings.HasPrefix(key, "$") {
			c.rulef("index-apps-tree", "%s: %s has invalid apps entry key %q", indexRel, display, key)
			continue
		}
		if key == "" || key == "." || key == ".." || strings.TrimSpace(key) != key || strings.ContainsAny(key, `/\`) {
			c.rulef("index-apps-tree", "%s: %s has invalid apps entry key %q", indexRel, display, key)
			continue
		}
		entry, ok := asMap(raw[key])
		if !ok {
			c.rulef("index-apps-tree", "%s: %s must be a mapping", indexRel, display)
			continue
		}
		childRel := path.Join(parentRel, key)

		rawProps, isDir := entry["$props"]
		if isDir {
			for field := range entry {
				if field != "$props" && strings.HasPrefix(field, "$") {
					c.rulef("index-apps-tree", "%s: %s has unknown directive %q", indexRel, display, field)
				}
			}
		}
		var props map[string]any
		if isDir {
			props, ok = asMap(rawProps)
			if !ok {
				c.rulef("index-apps-tree", "%s: %s.$props must be a mapping", indexRel, display)
				continue
			}
		} else {
			props = entry
		}

		c.validateDoc(props, st.fields, display)
		kind := stringValue(props["kind"])
		ignore := stringValue(props["ignore"])
		if ignore == "" {
			ignore = "none"
		}

		if kind == "contract" {
			if _, ok := props["contracts"]; !ok {
				c.rulef("index-apps-tree", "%s: %s kind=contract must declare contracts", indexRel, display)
			}
			if _, ok := props["gen"]; !ok {
				c.rulef("index-apps-tree", "%s: %s kind=contract must declare gen", indexRel, display)
			}
		}
		c.checkIndexAppContractRefs(props, display, contracts)
		c.checkIndexRefList(props, "gen", display)
		c.checkIndexRefList(props, "test", display)

		shape := "file"
		if isDir {
			shape = "dir"
		}
		st.declared[childRel] = shape
		st.ignored[childRel] = ignore

		if !c.skipCodeLayout {
			// 索引声明必须落地：非 ignore=git/all 的目录/文件必须存在且类型一致；
			// 反向漏项由 checkIndexAppsCoverage 对真实 apps/ 做全量遍历。
			info, err := os.Stat(filepath.Join(c.root, filepath.FromSlash(childRel)))
			switch {
			case err != nil && os.IsNotExist(err):
				if ignore != "git" && ignore != "all" {
					c.rulef("index-apps-tree", "%s: %s does not exist", indexRel, display)
				}
			case err != nil:
				c.rulef("schema.load", "%s: stat %s: %v", indexRel, display, err)
			case info.IsDir() != isDir:
				actual, declared := "file", "file"
				if info.IsDir() {
					actual = "dir"
				}
				if isDir {
					declared = "dir"
				}
				c.rulef("index-apps-tree", "%s: %s is declared as %s but is %s on disk", indexRel, display, declared, actual)
			}
		}

		if isDir {
			if ignore == "git" || ignore == "all" {
				continue
			}
			children := make(map[string]any, len(entry)-1)
			for childKey, childValue := range entry {
				if childKey != "$props" {
					children[childKey] = childValue
				}
			}
			c.walkIndexApps(childRel, display, children, st, contracts)
		}
	}
}

func (c *Checker) checkIndexAppContractRefs(props map[string]any, where string, contracts *indexState) {
	raw, ok := props["contracts"]
	if !ok {
		return
	}
	for i, item := range asList(raw) {
		id, _ := item.(string)
		if id == "" {
			continue
		}
		if _, ok := contracts.seenIDs[id]; !ok {
			c.rulef("index-apps-tree", "%s: %s.contracts[%d] %q is not a contract or template id in contracts", indexRel, where, i, id)
		}
	}
}

func (c *Checker) checkIndexAppsCoverage(st *indexAppsState) {
	root := filepath.Join(c.root, "apps")
	if _, err := os.Stat(root); err != nil {
		c.rulef("schema.load", "%s: stat apps: %v", indexRel, err)
		return
	}
	var missing []string
	err := filepath.WalkDir(root, func(current string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if current == root {
			return nil
		}
		rel, err := filepath.Rel(c.root, current)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if _, ok := st.declared[rel]; !ok {
			missing = append(missing, rel)
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			ignore := st.ignored[rel]
			if ignore == "git" || ignore == "all" {
				return filepath.SkipDir
			}
		}
		return nil
	})
	if err != nil {
		c.rulef("schema.load", "%s: walk apps: %v", indexRel, err)
		return
	}
	sort.Strings(missing)
	for _, rel := range missing {
		c.rulef("index-apps-tree", "%s: missing apps entry for %s", indexRel, rel)
	}
}

// checkIndexAppsGitIgnore 核对 ignore 语义与 Git 状态：
// git/all 是仅本地/忽略产物，不得包含已跟踪文件；ai 是“Git 跟踪但对 AI 隐藏”，必须被跟踪。
// 无 .git 或 git 命令不可用（如只复制 contracts 的夹具）时跳过。
func (c *Checker) checkIndexAppsGitIgnore(st *indexAppsState) {
	if _, err := os.Stat(filepath.Join(c.root, ".git")); err != nil {
		return
	}
	cmd := exec.Command("git", "-C", c.root, "ls-files", "-z")
	out, err := cmd.Output()
	if err != nil {
		return
	}
	var tracked []string
	for _, path := range strings.Split(string(out), "\x00") {
		if path != "" {
			tracked = append(tracked, path)
		}
	}
	sort.Strings(tracked)

	paths := make([]string, 0, len(st.ignored))
	for path := range st.ignored {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		ignore := st.ignored[path]
		if ignore != "git" && ignore != "all" && ignore != "ai" {
			continue
		}
		firstTracked := ""
		for _, trackedPath := range tracked {
			if trackedPath == path || strings.HasPrefix(trackedPath, path+"/") {
				firstTracked = trackedPath
				break
			}
		}
		switch ignore {
		case "git", "all":
			if firstTracked != "" {
				c.rulef("index-apps-tree", "%s: %s (ignore=%s) contains git-tracked file %s", indexRel, path, ignore, firstTracked)
			}
		case "ai":
			if firstTracked == "" {
				c.rulef("index-apps-tree", "%s: %s (ignore=ai) must be git-tracked", indexRel, path)
			}
		}
	}
}
