// gen_skeleton 为 index.yaml 中 kind=contract 的代码文件写入/校验骨架摘要。
// 骨架摘要固定在 apps 节点的 skeleton 字段；修改公开骨架后必须显式运行 make gen-skeleton 并提交变化。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/skeleton"
	"go.yaml.in/yaml/v4"
)

func main() {
	root := flag.String("root", "../..", "repository root")
	check := flag.Bool("check", false, "verify skeleton digests are up to date")
	flag.Parse()
	if err := run(*root, *check); err != nil {
		fmt.Fprintln(os.Stderr, "gen-skeleton:", err)
		os.Exit(1)
	}
}

func run(root string, check bool) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	indexPath := filepath.Join(abs, "contracts", "index.yaml")
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return err
	}
	rootNode := &doc
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		rootNode = doc.Content[0]
	}
	apps := mappingValue(rootNode, "apps")
	if apps == nil {
		return fmt.Errorf("contracts/index.yaml: apps is missing")
	}
	if !check {
		generated, err := skeleton.GeneratePlaceholders(abs)
		if err != nil {
			return err
		}
		for _, file := range generated {
			fmt.Println("generated placeholder", file)
		}
	}
	var changes, problems []string
	walk(abs, apps, "apps", check, &changes, &problems)
	if check {
		stale, err := skeleton.CheckPlaceholders(abs)
		if err != nil {
			return err
		}
		for _, file := range stale {
			problems = append(problems, fmt.Sprintf("%s: placeholder skeleton is stale; run make gen-skeleton", file))
		}
		if len(problems) > 0 {
			return fmt.Errorf("skeleton digests out of date:\n  %s", strings.Join(problems, "\n  "))
		}
		fmt.Println("gen-skeleton: OK")
		return nil
	}
	if len(changes) == 0 {
		fmt.Println("gen-skeleton: no changes")
		return nil
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return err
	}
	if err := os.WriteFile(indexPath, out, 0o644); err != nil {
		return err
	}
	for _, line := range changes {
		fmt.Println(line)
	}
	return nil
}

func walk(root string, node *yaml.Node, path string, check bool, changes, problems *[]string) {
	if node == nil || node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, val := node.Content[i], node.Content[i+1]
		if key.Value == "$props" || key.Value == "$desc" {
			continue
		}
		child := path + "/" + key.Value
		if val.Kind != yaml.MappingNode {
			continue
		}
		if mappingValue(val, "$props") != nil {
			walk(root, val, child, check, changes, problems)
			continue
		}
		kind := scalarValue(val, "kind")
		if kind != "contract" || !skeleton.Supported(child) {
			continue
		}
		body, err := os.ReadFile(filepath.Join(root, "apps", filepath.FromSlash(strings.TrimPrefix(child, "apps/"))))
		if err != nil {
			*problems = append(*problems, fmt.Sprintf("%s: %v", child, err))
			continue
		}
		want, err := skeleton.Digest(child, body)
		if err != nil {
			*problems = append(*problems, fmt.Sprintf("%s: %v", child, err))
			continue
		}
		have := scalarValue(val, "skeleton")
		if have == want {
			continue
		}
		if check {
			if have == "" {
				*problems = append(*problems, fmt.Sprintf("%s: missing skeleton", child))
			} else {
				*problems = append(*problems, fmt.Sprintf("%s: skeleton is stale; run make gen-skeleton", child))
			}
			continue
		}
		setScalar(val, "skeleton", want)
		*changes = append(*changes, fmt.Sprintf("skeleton %s", child))
	}
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func scalarValue(node *yaml.Node, key string) string {
	v := mappingValue(node, key)
	if v == nil || v.Kind != yaml.ScalarNode {
		return ""
	}
	return v.Value
}

func setScalar(node *yaml.Node, key, value string) {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			node.Content[i+1].Value = value
			return
		}
	}
	node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, &yaml.Node{Kind: yaml.ScalarNode, Value: value})
}
