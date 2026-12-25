// architecture_derived.go 校验 plug.architecture.tree 中目录节点的 derived 绑定：
// 声明 derived 的目录，其直属真实条目（显式 children 例外）必须与对应契约集合一一对应。
package check

import (
	"fmt"

	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

var archDerivedKinds = []string{
	"storage", "table", "enum", "entity", "query", "lifecycle",
	"http", "grpc", "graphql", "websocket", "socket", "external",
	"flow", "page", "widget", "module", "client",
}

// checkArchDerived 对每个 derived 目录核对“未被显式 children 声明”的直属条目集合：
// 契约集合中的每个 id 恰好对应一个真实条目，不允许缺失、多余或归一后重复。
func (c *Checker) checkArchDerived(t *archTree) {
	rel := t.rel
	derivedKinds := c.architectureDerivedKinds()
	derivedKindSet := map[string]bool{}
	for _, kind := range derivedKinds {
		derivedKindSet[kind] = true
	}
	for _, n := range t.ordered {
		if n.Derived == "" {
			continue
		}
		if !derivedKindSet[n.Derived] {
			c.rulef("architecture-derived", "%s: %s props.derived %q must be one of %s", rel, n.Path, n.Derived, strings.Join(derivedKinds, "/"))
			continue
		}
		if n.Kind != "dir" {
			c.rulef("architecture-derived", "%s: %s props.derived is only allowed on kind=dir nodes", rel, n.Path)
			continue
		}
		if n.effectiveIgnored {
			continue
		}
		expected, err := c.archDerivedExpected(n.Derived)
		if err != nil {
			c.rulef("architecture-derived", "%s: %s derived=%s: resolve contract set: %v", rel, n.Path, n.Derived, err)
			continue
		}
		c.checkArchDerivedEntries(rel, n, expected)
	}
}

// architectureDerivedKinds 从模板读取 derived 的合法枚举，避免脚本再维护一份词表。
// 仅在没有复制 _meta 的局部夹具中回退到内置词表。
func (c *Checker) architectureDerivedKinds() []string {
	schema, err := c.loadSchemaByType("plug.architecture")
	if err != nil {
		return archDerivedKinds
	}
	tree, ok := contractspec.FindField(schema.Fields, "tree")
	if !ok {
		return archDerivedKinds
	}
	props, ok := contractspec.FindField(tree.ItemFields, "props")
	if !ok {
		return archDerivedKinds
	}
	derived, ok := contractspec.FindField(props.Fields, "derived")
	if !ok || len(derived.Enum) == 0 {
		return archDerivedKinds
	}
	kinds := make([]string, 0, len(derived.Enum))
	for _, raw := range derived.Enum {
		if kind, ok := raw.(string); ok {
			kinds = append(kinds, kind)
		}
	}
	if len(kinds) == 0 {
		return archDerivedKinds
	}
	return kinds
}

func (c *Checker) checkArchDerivedEntries(rel string, n *archNode, expected map[string]bool) {
	// 显式声明的 child 是例外，不参与 derived 的“必须/不得”集合。
	// 隐式节点不在例外范围内；最终以真实文件系统条目为准，避免漏判未匹配目录规则的条目。
	explicit := map[string]bool{}
	for _, ch := range n.Children {
		if !ch.Implicit {
			explicit[ch.ID] = true
		}
	}
	entries, err := os.ReadDir(filepath.Join(c.root, n.Path))
	if err != nil {
		c.rulef("architecture-derived", "%s: %s derived=%s: read directory: %v", rel, n.Path, n.Derived, err)
		return
	}
	actual := map[string][]string{}
	covered := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if isIgnoredArchLocalFile(name) {
			continue
		}
		id, ok := archDerivedEntryID(n.Derived, name, entry.IsDir())
		if ok && expected[id] {
			covered[id] = true
			if !explicit[name] {
				actual[id] = append(actual[id], name)
			}
			continue
		}
		if explicit[name] {
			// 显式 children 是特殊例外：名字不合 derived 归一也不报错；
			// 若它恰好命中契约项则仍满足该项的存在性。
			continue
		}
		if !ok {
			c.rulef("architecture-derived", "%s: %s derived=%s: entry %q cannot map to a contract item; declare it explicitly in children to make it a special exception", rel, n.Path, n.Derived, name)
			continue
		}
		c.rulef("architecture-derived", "%s: %s derived=%s: unexpected entry %q maps to %q, which is not declared by the contract set; declare it explicitly in children to make it a special exception", rel, n.Path, n.Derived, name, id)
	}
	for id, names := range actual {
		if len(names) > 1 {
			sort.Strings(names)
			c.rulef("architecture-derived", "%s: %s derived=%s: duplicate entries for %s (%s); contract items must map one-to-one", rel, n.Path, n.Derived, id, strings.Join(names, ", "))
		}
	}
	missing := make([]string, 0)
	for id := range expected {
		if !covered[id] {
			missing = append(missing, id)
		}
	}
	sort.Strings(missing)
	for _, id := range missing {
		c.rulef("architecture-derived", "%s: %s derived=%s: missing entry for contract item %s", rel, n.Path, n.Derived, id)
	}
}

// archDerivedEntryID 把直属条目名归一为对应契约集合的条目 ID。
// 文件去掉扩展名（首个 . 之后全部去掉），目录保留目录名；module/client/storage
// 保持原标识（client 允许 kebab-case），其余统一归一到 snake_case。
func archDerivedEntryID(kind, name string, isDir bool) (string, bool) {
	base := name
	if !isDir {
		if i := strings.IndexByte(base, '.'); i >= 0 {
			base = base[:i]
		}
	}
	if base == "" {
		return "", false
	}
	if kind == "module" || kind == "client" || kind == "storage" {
		return base, true
	}
	words := archWordTokens(base)
	if len(words) == 0 {
		return "", false
	}
	return strings.Join(words, "_"), true
}

// archDerivedExpected 返回 derived 类型对应的契约条目 ID 集合。
// 只认契约文件 stem 或注册表 key，不读取生成物；契约本身是唯一真相源。
func (c *Checker) archDerivedExpected(kind string) (map[string]bool, error) {
	switch kind {
	case "storage":
		doc, err := c.loadYAML(filepath.Join(c.root, "contracts/data/storage.yaml"))
		if err != nil {
			return nil, err
		}
		out := map[string]bool{}
		for _, id := range archStringList(doc["supported_tables"]) {
			out[id] = true
		}
		return out, nil
	case "table":
		return archDerivedFileStems(c.root, "contracts/data/tables/*.yaml")
	case "enum":
		return archDerivedFileStems(c.root, "contracts/data/enums/*.yaml")
	case "entity":
		return archDerivedFileStems(c.root, "contracts/data/entities/*.yaml")
	case "query":
		return archDerivedFileStems(c.root, "contracts/data/queries/*.yaml")
	case "lifecycle":
		return archDerivedFileStems(c.root, "contracts/biz/lifecycles/*.yaml")
	case "http", "grpc", "graphql", "websocket", "socket", "external":
		return archDerivedFileStems(c.root, "contracts/biz/protocols/"+kind+"/*.yaml")
	case "flow":
		return archDerivedFileStems(c.root, "contracts/view/flows/*.yaml")
	case "page":
		return archDerivedFileStems(c.root, "contracts/view/pages/*.yaml")
	case "widget":
		return c.archDerivedWidgets()
	case "module", "client":
		return c.archDerivedRegistryKeys(kind)
	}
	return nil, fmt.Errorf("unknown derived kind %q", kind)
}

func archDerivedFileStems(root, pattern string) (map[string]bool, error) {
	files, err := filepath.Glob(filepath.Join(root, pattern))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, file := range files {
		name := filepath.Base(file)
		if name == "_base.yaml" || strings.HasPrefix(name, ".") {
			continue
		}
		if filepath.Ext(name) != ".yaml" {
			continue
		}
		out[strings.TrimSuffix(name, ".yaml")] = true
	}
	return out, nil
}

func (c *Checker) archDerivedRegistryKeys(kind string) (map[string]bool, error) {
	doc, err := c.loadYAML(filepath.Join(c.root, "contracts/plug/registry.yaml"))
	if err != nil {
		return nil, err
	}
	field := "modules"
	if kind == "client" {
		field = "clients"
	}
	items, ok := asMap(doc[field])
	if !ok {
		return nil, fmt.Errorf("plug.registry.%s must be a map", field)
	}
	out := map[string]bool{}
	for id := range items {
		out[id] = true
	}
	return out, nil
}

func (c *Checker) archDerivedWidgets() (map[string]bool, error) {
	doc, err := c.loadYAML(filepath.Join(c.root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, groupName := range []string{"page", "layout", "navigation", "input", "display", "feedback", "action"} {
		group, ok := asMap(doc[groupName])
		if !ok {
			return nil, fmt.Errorf("_widgets.%s must be a map", groupName)
		}
		for name, raw := range group {
			if strings.HasPrefix(name, "$") {
				continue
			}
			if _, ok := asMap(raw); !ok {
				continue
			}
			if out[name] {
				return nil, fmt.Errorf("duplicate widget name %q in _widgets", name)
			}
			out[name] = true
		}
	}
	return out, nil
}
