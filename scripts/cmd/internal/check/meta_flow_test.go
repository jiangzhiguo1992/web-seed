package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"go.yaml.in/yaml/v4"
)

// TestMetaContractsRejectTruncatedFlowTypes 全量审计 _meta：单行 flow mapping 中若直接写含逗号的泛型 type，
// YAML 会把它拆成多个键，导致 type 被截断。要求所有 meta 都能严格加载，且不存在被拆出的类型残片键。
func TestMetaContractsRejectTruncatedFlowTypes(t *testing.T) {
	root := repoRoot(t)
	files := glob(root, "contracts/_meta/*.yaml")
	if len(files) == 0 {
		t.Fatal("no _meta contracts found")
	}
	for _, file := range files {
		rel, err := filepath.Rel(root, file)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		doc, err := loadYAML(file)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		node, err := loadYAMLNode(file)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		var walk func(*yaml.Node, string)
		walk = func(n *yaml.Node, path string) {
			if n == nil {
				return
			}
			switch n.Kind {
			case yaml.DocumentNode, yaml.SequenceNode:
				for _, child := range n.Content {
					walk(child, path)
				}
			case yaml.MappingNode:
				for i := 0; i+1 < len(n.Content); i += 2 {
					k, v := n.Content[i], n.Content[i+1]
					if k.Kind == yaml.ScalarNode {
						if strings.ContainsAny(k.Value, "<>") || (strings.HasPrefix(k.Value, "_types.") && k.Value != "type") {
							t.Errorf("%s %s: suspicious key %q (flow-mapping type likely split at comma)", rel, path, k.Value)
						}
						if k.Value == "type" && v.Kind == yaml.ScalarNode {
							if strings.Count(v.Value, "<") != strings.Count(v.Value, ">") {
								t.Errorf("%s %s.type: unbalanced generic type %q", rel, path, v.Value)
							}
						}
					}
					walk(v, path+"."+k.Value)
				}
			}
		}
		walk(node, "")
		id, _ := doc["id"].(string)
		if !strings.HasPrefix(id, "meta.") || strings.HasPrefix(filepath.Base(rel), "_") {
			continue
		}
		if _, _, err := contractspec.LoadSchemaByType(root, strings.TrimPrefix(id, "meta.")); err != nil {
			t.Errorf("%s (%s): strict schema load failed: %v", rel, id, err)
		}
	}
}
