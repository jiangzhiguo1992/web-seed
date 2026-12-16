// gen_rbac 把 platform.rbac 投影为人读的 RBAC 总览（权限点目录与三类权限要求索引）。
//
// 只读 contracts/；生成物写 docs/contracts/generated/rbac.md。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type permissionDoc struct {
	ID          string   `yaml:"id"`
	Resource    string   `yaml:"resource"`
	Action      string   `yaml:"action"`
	Description string   `yaml:"description"`
	UsedBy      []string `yaml:"used_by"`
}

type requirementAction struct {
	Action      string   `yaml:"action"`
	Permissions []string `yaml:"permissions"`
}

type requirementProtocol struct {
	Protocol    string   `yaml:"protocol"`
	Permissions []string `yaml:"permissions"`
}

type requirementService struct {
	Service     string   `yaml:"service"`
	Permissions []string `yaml:"permissions"`
}

type requirementsDoc struct {
	Actions   []requirementAction   `yaml:"actions"`
	Protocols []requirementProtocol `yaml:"protocols"`
	Services  []requirementService  `yaml:"services"`
}

type rbacDoc struct {
	Permissions  []permissionDoc `yaml:"permissions"`
	Requirements requirementsDoc `yaml:"requirements"`
}

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "verify generated file is up to date")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	body, err := generate(abs)
	if err != nil {
		fail(err)
	}
	target := filepath.Join(abs, "docs/contracts/generated/rbac.md")
	if *check {
		existing, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(existing, body) {
			fmt.Fprintln(os.Stderr, "gen-rbac: generated file is stale; run make gen-rbac")
			os.Exit(1)
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		fail(err)
	}
	if err := os.WriteFile(target, body, 0o644); err != nil {
		fail(err)
	}
	fmt.Println("gen-rbac: wrote", target)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-rbac:", err)
	os.Exit(1)
}

func esc(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ")
}

func generate(root string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(root, "contracts/platform/rbac.yaml"))
	if err != nil {
		return nil, err
	}
	var doc rbacDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	actionPermissions := map[string]int{}
	for _, p := range doc.Permissions {
		actionPermissions[p.Action]++
	}

	var b strings.Builder
	b.WriteString("# RBAC 总览\n\n")
	b.WriteString("> 本文件由 `make gen-rbac` 生成，禁止手改。来源：`contracts/platform/rbac.yaml`。\n")
	b.WriteString("> 权限点目录是唯一授权词表；权限由三类载体声明，并以 `requirements.actions` / `requirements.protocols` / `requirements.services` 三组做双向索引。\n")
	b.WriteString("> `permissions[].used_by` 是引用该权限的 requirements 条目全限定 ID 集合，由 `gen-graph` 写入，禁止手改。\n\n")
	b.WriteString("## 统计\n\n")
	b.WriteString("| 维度 | 数量 |\n|---|---:|\n")
	fmt.Fprintf(&b, "| permissions | %d |\n", len(doc.Permissions))
	fmt.Fprintf(&b, "| requirements.actions | %d |\n", len(doc.Requirements.Actions))
	fmt.Fprintf(&b, "| requirements.protocols | %d |\n", len(doc.Requirements.Protocols))
	fmt.Fprintf(&b, "| requirements.services | %d |\n\n", len(doc.Requirements.Services))

	b.WriteString("| 权限类型 | permissions |\n|---|---:|\n")
	actions := make([]string, 0, len(actionPermissions))
	for action := range actionPermissions {
		actions = append(actions, action)
	}
	sort.Strings(actions)
	for _, action := range actions {
		fmt.Fprintf(&b, "| %s | %d |\n", esc(action), actionPermissions[action])
	}

	b.WriteString("\n## 权限点\n\n| id | resource | action | description | used_by |\n|---|---|---|---|---|\n")
	for _, p := range doc.Permissions {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", esc(p.ID), esc(p.Resource), esc(p.Action), esc(p.Description), esc(strings.Join(p.UsedBy, "<br>")))
	}

	b.WriteString("\n## requirements.actions\n\n| action | permissions |\n|---|---|\n")
	for _, r := range doc.Requirements.Actions {
		fmt.Fprintf(&b, "| `%s` | %s |\n", esc(r.Action), esc(strings.Join(r.Permissions, ", ")))
	}
	b.WriteString("\n## requirements.protocols\n\n| protocol | permissions |\n|---|---|\n")
	for _, r := range doc.Requirements.Protocols {
		fmt.Fprintf(&b, "| `%s` | %s |\n", esc(r.Protocol), esc(strings.Join(r.Permissions, ", ")))
	}
	b.WriteString("\n## requirements.services\n\n| service | permissions |\n|---|---|\n")
	for _, r := range doc.Requirements.Services {
		fmt.Fprintf(&b, "| `%s` | %s |\n", esc(r.Service), esc(strings.Join(r.Permissions, ", ")))
	}
	return []byte(b.String()), nil
}
