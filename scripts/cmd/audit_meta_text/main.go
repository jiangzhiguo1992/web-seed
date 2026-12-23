// audit_meta_text 审计 _meta 规则文本中的字段路径与已移除词汇。
// 只做静态提示，不进入 contract-check 闸门；用于发现“规则文本还在描述已删除字段”的残留。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"go.yaml.in/yaml/v4"
)

type legacyTerm struct {
	term string
	hint string
	only string // 仅对该 meta type 生效
}

var legacyTerms = []legacyTerm{
	{"presentation", "v9 已删除 info.presentation", ""},
	{"refs", "v9 已删除 info.refs", ""},
	{"capability", "页面引用应写 service/operation", ""},
	{"available_when", "页面动作已删除 available_when", ""},
	{"receivers", "v9 已删除 receivers", ""},
	{"childrens", "字段名应为 children", ""},
	{"props.values", "v9 已删除 props.values", ""},
	{"views.state", "v9 已删除 views.state", ""},
	{"sources.fields", "v9 已删除 sources.fields", ""},
	{"source.fields", "v9 已删除 source.fields", ""},
	{"bind.to", "字段绑定不再写 bind.to", ""},
	{"minLength", "页面契约不再声明 minLength", ""},
	{"page.fields", "页面没有顶层 fields", ""},
	{"routes.nav", "页面路由引用已更名为 routes.pages", "pages"},
	{"routes.overlay", "页面弹框引用已更名为 routes.popups", "pages"},
	{"page_widget.props", "页面 widget 已改用 bind，类型与字段位于 sources.actions[].schema", ""},
	{"props.fields", "页面 widget 不再声明 props.fields", "pages"},
	{"kind=perm", "页面动作不再使用 kind=perm，权限由 feature.flows step.permissions 承载", "pages"},
	{"steps.permissions", "页面动作步骤已移除 permissions", "pages"},
	{"close_self", "关闭当前页面使用 views.kind=page_out/iframe_out/popup_out", ""},
	{"close_page", "关闭其他页面使用 views.kind=page_out/iframe_out/popup_out", ""},
	{"open_page", "打开页面、iframe、弹框分别使用 page_in/iframe_in/popup_in", ""},
	{"pipelines", "flow 已删除 pipelines；operation 是唯一入口", "feature.flows"},
	{"when.expr", "when 分支改用 description 软约束描述", "feature.flows"},
}

var externalRoots = map[string]bool{
	"data": true, "cap": true, "feature": true, "platform": true,
	"meta": true, "project": true, "_types": true, "http": true, "https": true,
	"openapi": true, "json": true, "jwt": true, "rfc3339": true, "sql": true,
	"go": true, "ts": true, "ui": true, "api": true, "pii": true, "db": true,
}

var aliasRoots = map[string]bool{
	"page": true, "pages": true, "mount": true, "action": true, "actions": true,
	"step": true, "steps": true, "info": true, "query": true, "storage": true,
	"index": true, "model": true, "dispatch": true, "lifecycle": true, "field": true,
	"then": true, "widget": true, "entity": true, "brand": true, "theme": true,
	"protocols": true, "components": true, "body": true, "header": true, "response": true,
	"request": true, "status": true, "content": true, "schema": true, "wire": true, "middleware": true, "routing": true, "versioning": true,
	"basics": true, "customs": true, "structures": true, "schemas": true, "renders": true,
}

var specKeys = map[string]bool{
	"key_patterns": true, "min_items": true, "max_items": true, "min_len": true,
	"max_len": true, "pattern": true, "required": true, "type": true, "types": true,
	"description": true, "default": true, "enum": true, "unique": true, "unique_key": true,
	"generated": true, "write": true, "root_map": true, "items": true, "properties": true,
	"additionalProperties": true, "const": true, "fields": true,
	"item_fields": true, "node_ref": true, "len": true, "min": true, "max": true,
}

var dottedRe = regexp.MustCompile(`\b([a-z][a-zA-Z0-9_]*(?:\.[a-z][a-zA-Z0-9_]*)+)\b`)
var backtickRe = regexp.MustCompile("`([^`]+)`")

type schemaText struct {
	file   string
	typ    string
	texts  []string
	fields map[string]bool // 当前类型的字段路径（大写无关，单复数归一）
	enums  map[string]bool
}

func main() {
	root := flag.String("root", ".", "repository root")
	strict := flag.Bool("strict", false, "legacy 词命中时返回非零退出码")
	flag.Parse()

	schemas, err := loadMetaSchemas(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "audit-meta-text: %v\n", err)
		os.Exit(1)
	}
	global := map[string]bool{}
	enumValues := map[string]bool{}
	for _, s := range schemas {
		for p := range s.fields {
			global[p] = true
		}
	}
	loadEnums(schemas, enumValues)
	fieldRoots := map[string]bool{}
	for p := range global {
		for _, seg := range strings.Split(p, ".") {
			fieldRoots[seg] = true
		}
	}

	legacyHits := 0
	warnings := 0
	for _, s := range schemas {
		if skipType(s.typ) {
			continue
		}
		for _, text := range s.texts {
			for _, term := range legacyTerms {
				if term.only != "" && term.only != s.typ {
					continue
				}
				if containsTerm(text, term.term) {
					fmt.Printf("legacy %s: %s (%s)\n", s.file, term.term, term.hint)
					legacyHits++
				}
			}
			for _, token := range extractTokens(text) {
				segs, ok := normalizeToken(token)
				if !ok {
					continue
				}
				if skipToken(segs, enumValues) {
					continue
				}
				if pathMatches(segs, s.fields) {
					continue
				}
				// key_patterns / min_items 等约束键不是字段，但合法地写在字段路径末尾：
				// 只有前缀确实匹配当前类型字段时才抑制，不能因为末段是 specKey 就全局放过。
				if len(segs) > 1 && specKeys[strings.ToLower(segs[len(segs)-1])] && pathMatches(segs[:len(segs)-1], s.fields) {
					continue
				}
				if pathMatches(segs, global) {
					fmt.Printf("cross-type %s: %s (only matches another meta type; review manually)\n", s.file, token)
					warnings++
					continue
				}
				if fieldRoots[segs[0]] || len(segs) > 1 {
					fmt.Printf("unresolved %s: %s (no matching field path in this meta type)\n", s.file, token)
					warnings++
				}
			}
		}
	}
	fmt.Printf("audit-meta-text: %d legacy, %d path warning(s)\n", legacyHits, warnings)
	if *strict && legacyHits > 0 {
		os.Exit(1)
	}
}

func loadMetaSchemas(root string) ([]*schemaText, error) {
	files, err := filepath.Glob(filepath.Join(root, "contracts/_meta/*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var out []*schemaText
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var head struct {
			ID string `yaml:"id"`
		}
		if err := yaml.Unmarshal(b, &head); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		typ, ok := contractspec.MetaTypeFromID(head.ID)
		if !ok || contractspec.IsMetaVocabularyID(head.ID) {
			continue
		}
		schema, err := contractspec.LoadSchema(file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		s := &schemaText{file: filepath.Base(file), typ: typ, fields: map[string]bool{}, enums: map[string]bool{}}
		for _, r := range schema.Rules {
			s.texts = append(s.texts, r.Text)
		}
		collectFields(schema.Fields, nil, s.fields, 0)
		collectEnums(schema.Fields, s.enums, 0)
		for name, fields := range schema.Nodes {
			prefix := []string{"nodes", name}
			s.fields[pathKey(prefix)] = true
			collectFields(fields, prefix, s.fields, 0)
		}
		out = append(out, s)
	}
	return out, nil
}

func skipType(typ string) bool {
	switch typ {
	case "styles", "widgets", "types", "platform.errors":
		return true
	}
	return false
}

func collectFields(fields []contractspec.Field, prefix []string, out map[string]bool, depth int) {
	if depth > 24 {
		return
	}
	for _, f := range fields {
		if f.Name == "" || strings.HasPrefix(f.Name, "$") {
			continue
		}
		p := append(append([]string{}, prefix...), f.Name)
		out[pathKey(p)] = true
		collectFields(f.Fields, p, out, depth+1)
		collectFields(f.ItemFields, p, out, depth+1)
		collectFields(f.NodeFields, p, out, depth+1)
	}
}

func loadEnums(schemas []*schemaText, out map[string]bool) {
	for _, s := range schemas {
		for e := range s.enums {
			out[e] = true
		}
	}
}

func collectEnums(fields []contractspec.Field, out map[string]bool, depth int) {
	if depth > 24 {
		return
	}
	for _, f := range fields {
		for _, v := range f.Enum {
			out[strings.ToLower(fmt.Sprint(v))] = true
		}
		collectEnums(f.Fields, out, depth+1)
		collectEnums(f.ItemFields, out, depth+1)
		collectEnums(f.NodeFields, out, depth+1)
	}
}

func extractTokens(text string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(token string) {
		token = strings.TrimSpace(token)
		if token != "" && !seen[token] {
			seen[token] = true
			out = append(out, token)
		}
	}
	for _, m := range backtickRe.FindAllStringSubmatch(text, -1) {
		add(m[1])
	}
	for _, m := range dottedRe.FindAllStringSubmatch(text, -1) {
		add(m[1])
	}
	return out
}

func normalizeToken(token string) ([]string, bool) {
	token = strings.TrimSpace(strings.Trim(token, "`,;:。；："))
	if token == "" || strings.ContainsAny(token, "/{}*<>$():") {
		return nil, false
	}
	segs := strings.Split(token, ".")
	for _, s := range segs {
		if s == "" {
			return nil, false
		}
	}
	// package.json、go.mod、*.sh 等文件名不是字段路径。
	switch strings.ToLower(segs[len(segs)-1]) {
	case "json", "yaml", "yml", "toml", "mod", "sum", "sh", "md", "ts", "vue", "go":
		return nil, false
	}
	return segs, true
}

func skipToken(segs []string, enumValues map[string]bool) bool {
	root := strings.ToLower(segs[0])
	if externalRoots[root] || aliasRoots[root] {
		return true
	}
	for _, s := range segs {
		if strings.EqualFold(s, "http") || strings.EqualFold(s, "https") {
			return true
		}
	}
	// specKeys/enum 值只用于抑制单词枚举或字段名，不能用于抑制多段路径。
	// 否则 routes.description、steps.state 这类已经失效的路径会因为末段恰好是通用字段名而被静默放过。
	if len(segs) == 1 {
		last := strings.ToLower(segs[0])
		if specKeys[last] || enumValues[last] || enumValues[singular(last)] {
			return true
		}
	}
	return false
}

func pathMatches(tok []string, paths map[string]bool) bool {
	if len(tok) > 1 && (tok[0] == "permissions" && tok[1] == "boundaries") {
		return true // platform.rbac 的跨契约路径
	}
	candidates := [][]string{tok}
	if len(tok) > 1 {
		candidates = append(candidates, tok[1:])
	}
	for p := range paths {
		psegs := strings.Split(p, ".")
		for _, c := range candidates {
			if len(c) <= len(psegs) && equalSegs(c, psegs[len(psegs)-len(c):]) {
				return true
			}
		}
	}
	return false
}

func equalSegs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if singular(a[i]) != singular(b[i]) {
			return false
		}
	}
	return true
}

func singular(s string) string {
	s = strings.ToLower(s)
	if strings.HasSuffix(s, "ies") && len(s) > 3 {
		return s[:len(s)-3] + "y"
	}
	if strings.HasSuffix(s, "s") && !strings.HasSuffix(s, "ss") && len(s) > 1 {
		return s[:len(s)-1]
	}
	return s
}

func pathKey(segs []string) string {
	parts := make([]string, len(segs))
	for i, s := range segs {
		parts[i] = s
	}
	return strings.Join(parts, ".")
}

func containsTerm(text, term string) bool {
	if strings.Contains(term, ".") || strings.Contains(term, "[]") {
		return strings.Contains(text, term)
	}
	re := regexp.MustCompile(`(?i)(^|[^a-zA-Z0-9_])` + regexp.QuoteMeta(term) + `([^a-zA-Z0-9_]|$)`)
	return re.MatchString(text)
}
