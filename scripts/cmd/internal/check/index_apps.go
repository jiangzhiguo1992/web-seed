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

	"github.com/yourorg/web-seed/scripts/cmd/internal/skeleton"
)

type indexAppsState struct {
	declared map[string]string   // apps 内路径 -> dir/file（按索引结构声明）
	ignored  map[string]string   // apps 内路径 -> ignore
	kinds    map[string]string   // apps 内路径 -> kind
	refs     map[string][]string // 契约 ID -> 引用它的、实际存在的实现路径
	fields   []Field             // 来自 _meta/index.yaml 的 nodes.app_props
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
		kinds:    map[string]string{},
		refs:     map[string][]string{},
		fields:   fields,
	}
	c.walkIndexApps("apps", "apps", raw, st, contracts)
	c.checkIndexTemplateApps(st, contracts)
	if c.skipCodeLayout {
		return
	}
	c.checkIndexAppsCoverage(st)
	c.checkIndexAppsGitIgnore(st)
	c.checkIndexContractCoverage(st, contracts)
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

		declaredContracts := asList(props["contracts"])
		hasContracts := len(declaredContracts) > 0
		_, hasGen := props["gen"]
		switch kind {
		case "contract":
			if !hasContracts {
				c.rulef("index-apps-tree", "%s: %s kind=contract must declare contracts", indexRel, display)
			}
		case "generated":
			if !hasContracts {
				c.rulef("index-apps-tree", "%s: %s kind=generated must declare contracts", indexRel, display)
			}
			if !hasGen {
				c.rulef("index-apps-tree", "%s: %s kind=generated must declare gen", indexRel, display)
			}
		case "infra":
			if hasContracts {
				c.rulef("index-apps-tree", "%s: %s kind=infra must not declare contracts", indexRel, display)
			}
			if hasGen {
				c.rulef("index-apps-tree", "%s: %s kind=infra must not declare gen", indexRel, display)
			}
		case "free":
			if ignore != "git" && ignore != "all" {
				c.rulef("index-apps-tree", "%s: %s kind=free must use ignore=git or all", indexRel, display)
			}
			if hasContracts || hasGen {
				c.rulef("index-apps-tree", "%s: %s kind=free must not declare contracts or gen", indexRel, display)
			}
		}
		if (ignore == "git" || ignore == "all") && kind != "free" {
			c.rulef("index-apps-tree", "%s: %s (ignore=%s) must be kind=free", indexRel, display, ignore)
		}
		if kind == "contract" || kind == "generated" {
			if !hasContracts {
				c.rulef("index-apps-tree", "%s: %s kind=%s must declare non-empty contracts", indexRel, display, kind)
			}
		}
		c.checkIndexAppContractRefs(props, display, contracts)
		c.checkIndexRefList(props, "gen", display)
		c.checkIndexRefList(props, "test", display)
		if (ignore == "git" || ignore == "all") && hasContracts {
			c.rulef("index-apps-tree", "%s: %s (ignore=%s) must not declare contracts", indexRel, display, ignore)
		}
		if _, ok := props["skeleton"]; ok && kind != "contract" {
			c.rulef("index-contract-skeleton", "%s: %s skeleton is only allowed for kind=contract", indexRel, display)
		}
		if !c.skipCodeLayout && kind == "contract" && !isDir && skeleton.Supported(childRel) {
			want, _ := props["skeleton"].(string)
			if want == "" {
				c.rulef("index-contract-skeleton", "%s: %s kind=contract code file must declare skeleton", indexRel, display)
			} else {
				body, readErr := os.ReadFile(filepath.Join(c.root, filepath.FromSlash(childRel)))
				if readErr == nil {
					got, digestErr := skeleton.Digest(childRel, body)
					if digestErr != nil {
						c.rulef("index-contract-skeleton", "%s: %s skeleton digest failed: %v", indexRel, display, digestErr)
					} else if got != want {
						c.rulef("index-contract-skeleton", "%s: %s skeleton is stale or edited; run make gen-skeleton only for intentional skeleton changes", indexRel, display)
					}
				}
			}
		}

		shape := "file"
		if isDir {
			shape = "dir"
		}
		st.declared[childRel] = shape
		st.ignored[childRel] = ignore
		st.kinds[childRel] = kind

		exists := true
		if !c.skipCodeLayout {
			// 索引声明必须落地：非 ignore=git/all 的目录/文件必须存在且类型一致；
			// 反向漏项由 checkIndexAppsCoverage 对真实 apps/ 做全量遍历。
			info, err := os.Stat(filepath.Join(c.root, filepath.FromSlash(childRel)))
			switch {
			case err != nil && os.IsNotExist(err):
				exists = false
				if ignore != "git" && ignore != "all" {
					c.rulef("index-apps-tree", "%s: %s does not exist", indexRel, display)
				}
			case err != nil:
				exists = false
				c.rulef("schema.load", "%s: stat %s: %v", indexRel, display, err)
			case info.IsDir() != isDir:
				exists = false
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
		if exists && ignore != "git" && ignore != "all" {
			for _, item := range declaredContracts {
				if id, _ := item.(string); id != "" {
					st.refs[id] = append(st.refs[id], childRel)
				}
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

// checkIndexContractCoverage 做反向覆盖对账：应用条目 -> 契约的存在性已在
// checkIndexAppContractRefs 校验；这里要求每个非 index 契约叶至少被一个实际存在、
// 非 git/all 忽略且 kind 为 contract/generated 的实现落点直接引用。模板的 apps 对账
// 单独由 checkIndexTemplateApps 校验，不能用模板引用替代具体契约落点。
func (c *Checker) checkIndexContractCoverage(st *indexAppsState, contracts *indexState) {
	covered := map[string]bool{}
	for id, paths := range st.refs {
		if len(paths) > 0 {
			covered[id] = true
		}
	}
	var missing []string
	for _, leaf := range contracts.contractLeaves {
		if leaf.id == "" || leaf.id == "index" {
			continue
		}
		if !covered[leaf.id] {
			missing = append(missing, leaf.id)
		}
	}
	sort.Strings(missing)
	for _, id := range missing {
		c.rulef("index-contract-coverage", "%s: contract %s has no implementation file or directory under apps", indexRel, id)
	}
}

// checkIndexTemplateApps 校验模板 apps 与 apps 节点 contracts 的双向对账：
// 模板只允许指向真实存在且 kind 为 contract/generated 的 apps 路径，且该节点必须
// 反向声明这个模板；每个模板的 apps 集合必须精确等于所有反向引用它的路径集合。
func (c *Checker) checkIndexTemplateApps(st *indexAppsState, contracts *indexState) {
	for _, tpl := range contracts.templates {
		if tpl.id == "" {
			continue
		}
		expected := map[string]bool{}
		for _, rel := range st.refs[tpl.id] {
			expected[rel] = true
		}
		declared := map[string]bool{}
		for _, raw := range tpl.apps {
			if !strings.HasPrefix(raw, "apps/") {
				c.rulef("index-template-apps", "%s: template %s apps entry %q must start with apps/", indexRel, tpl.id, raw)
				continue
			}
			rel := strings.TrimPrefix(raw, "apps/")
			if strings.Contains(rel, "..") || strings.HasPrefix(rel, "/") {
				c.rulef("index-template-apps", "%s: template %s apps entry %q is not a clean apps path", indexRel, tpl.id, raw)
				continue
			}
			declared[raw] = true
			kind, ok := st.kinds[raw]
			if !ok {
				c.rulef("index-template-apps", "%s: template %s apps entry %q is not in the apps tree", indexRel, tpl.id, raw)
				continue
			}
			if kind != "contract" && kind != "generated" {
				c.rulef("index-template-apps", "%s: template %s apps entry %q must have kind contract or generated, got %s", indexRel, tpl.id, raw, kind)
			}
			if !expected[raw] {
				c.rulef("index-template-apps", "%s: template %s lists %q but that apps node contracts does not include %s", indexRel, tpl.id, raw, tpl.id)
			}
		}
		for rel := range expected {
			if !declared[rel] {
				c.rulef("index-template-apps", "%s: template %s apps is missing %q (referenced by the apps node contracts)", indexRel, tpl.id, rel)
			}
		}
		if tpl.id == "meta.index" {
			if len(tpl.apps) > 0 {
				c.rulef("index-template-apps", "%s: template meta.index apps must be empty", indexRel)
			}
			continue
		}
		if len(tpl.apps) == 0 {
			c.rulef("index-template-apps", "%s: template %s must have at least one apps path", indexRel, tpl.id)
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
