// gen_contract_readme 用 index.yaml 与 _meta 刷新 contracts/README.md 的契约清单自动列。
//
// 分组、职责与选型判据由人工维护；实例位置、必填领域字段、生成命令、规则测试、
// 禁止事项及其覆盖校验由 _meta 与 index.yaml 生成，避免文档与契约源漂移。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

const (
	readmeRel   = "contracts/README.md"
	beginMarker = "<!-- BEGIN GENERATED CONTRACT TABLE (make gen-contract-readme) -->"
	endMarker   = "<!-- END GENERATED CONTRACT TABLE -->"
)

var typeCellRe = regexp.MustCompile("^\\[`([^`]+)`\\]\\([^)]*\\)$")

var commonFields = map[string]bool{
	"id": true, "summary": true, "schema_version": true, "stability": true,
	"do_not": true, "owner_module": true, "owner_client": true,
}

type tableRow struct {
	group          string
	typ            string
	responsibility string
	selection      string
}

type metaFile struct {
	id  string
	rel string
	doc map[string]any
}

type aggregate struct {
	gens  map[string]bool
	tests map[string]bool
}

type sources struct {
	meta          map[string]metaFile
	aggregates    map[string]*aggregate
	contractTypes map[string]bool
}

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "fail if contracts/README.md is stale")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	content, err := build(abs)
	if err != nil {
		fail(err)
	}
	target := filepath.Join(abs, readmeRel)
	if *check {
		got, err := os.ReadFile(target)
		if err != nil {
			fail(err)
		}
		if !bytes.Equal(got, content) {
			fail(fmt.Errorf("%s is stale; run make gen-contract-readme", target))
		}
		fmt.Println("contract-readme: OK")
		return
	}
	if err := os.WriteFile(target, content, 0o644); err != nil {
		fail(err)
	}
	fmt.Println("generated", target)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-contract-readme:", err)
	os.Exit(1)
}

func build(root string) ([]byte, error) {
	readmePath := filepath.Join(root, readmeRel)
	raw, err := os.ReadFile(readmePath)
	if err != nil {
		return nil, err
	}
	text := string(raw)
	start := strings.Index(text, beginMarker)
	end := strings.Index(text, endMarker)
	if start < 0 || end < 0 || end < start {
		return nil, fmt.Errorf("%s: generated contract table markers are missing or out of order", readmeRel)
	}
	block := text[start+len(beginMarker) : end]
	rows, err := parseTableRows(block)
	if err != nil {
		return nil, err
	}
	src, err := loadSources(root)
	if err != nil {
		return nil, err
	}
	if err := checkRows(rows, src); err != nil {
		return nil, err
	}
	table, err := renderTable(root, rows, src)
	if err != nil {
		return nil, err
	}
	next := text[:start+len(beginMarker)] + "\n" + table + "\n" + text[end:]
	return []byte(next), nil
}

func parseTableRows(block string) ([]tableRow, error) {
	var rows []tableRow
	seen := map[string]bool{}
	for _, line := range strings.Split(block, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := splitRow(line)
		if len(cells) == 0 || cells[0] == "分组" || strings.Trim(cells[0], ": -") == "" {
			continue
		}
		if len(cells) != 9 {
			return nil, fmt.Errorf("%s: contract table row must have 9 columns: %s", readmeRel, line)
		}
		match := typeCellRe.FindStringSubmatch(cells[1])
		if match == nil {
			return nil, fmt.Errorf("%s: contract type cell must link and code the contract type: %s", readmeRel, cells[1])
		}
		typ := match[1]
		if seen[typ] {
			return nil, fmt.Errorf("%s: duplicate contract type row %s", readmeRel, typ)
		}
		seen[typ] = true
		rows = append(rows, tableRow{
			group:          cells[0],
			typ:            typ,
			responsibility: cells[3],
			selection:      cells[4],
		})
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s: contract table is empty", readmeRel)
	}
	return rows, nil
}

func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func loadSources(root string) (*sources, error) {
	src := &sources{
		meta:          map[string]metaFile{},
		aggregates:    map[string]*aggregate{},
		contractTypes: map[string]bool{},
	}
	files, err := filepath.Glob(filepath.Join(root, "contracts/_meta/*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	for _, file := range files {
		doc, err := readYAML(file)
		if err != nil {
			return nil, err
		}
		id, _ := doc["id"].(string)
		if id == "" {
			return nil, fmt.Errorf("%s: missing id", file)
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return nil, err
		}
		src.meta[id] = metaFile{id: id, rel: filepath.ToSlash(rel), doc: doc}
	}

	index, err := readYAML(filepath.Join(root, "contracts/index.yaml"))
	if err != nil {
		return nil, err
	}
	contracts, _ := index["contracts"].(map[string]any)
	for group, raw := range contracts {
		if strings.HasPrefix(group, "_") || group == "README" || group == "index" {
			continue
		}
		doc, _ := raw.(map[string]any)
		walkIndexLeaves(doc, func(metaID string, leaf map[string]any) {
			typ := displayType(metaID, leaf)
			src.contractTypes[typ] = true
			agg := src.aggregates[metaID]
			if agg == nil {
				agg = &aggregate{gens: map[string]bool{}, tests: map[string]bool{}}
				src.aggregates[metaID] = agg
			}
			for _, gen := range stringList(leaf["gen"]) {
				agg.gens[gen] = true
			}
			for _, test := range stringList(leaf["test"]) {
				agg.tests[filepath.Base(filepath.ToSlash(test))] = true
			}
		})
	}
	return src, nil
}

func walkIndexLeaves(node map[string]any, visit func(string, map[string]any)) {
	if node == nil {
		return
	}
	if metaID, _ := node["meta"].(string); metaID != "" {
		if _, ok := node["id"]; ok {
			visit(metaID, node)
			return
		}
	}
	for key, raw := range node {
		if strings.HasPrefix(key, "$") {
			continue
		}
		if child, ok := raw.(map[string]any); ok {
			walkIndexLeaves(child, visit)
		}
	}
}

func displayType(metaID string, _ map[string]any) string {
	if metaID == "meta.types" {
		return "data.types"
	}
	return strings.TrimPrefix(metaID, "meta.")
}

func checkRows(rows []tableRow, src *sources) error {
	allowed := map[string]bool{}
	for typ := range src.contractTypes {
		allowed[typ] = true
	}
	for id := range src.meta {
		suffix := strings.TrimPrefix(id, "meta.")
		if !src.contractTypes[suffix] {
			allowed["meta."+suffix] = true
		}
	}
	got := map[string]bool{}
	for _, row := range rows {
		got[row.typ] = true
		if !allowed[row.typ] {
			return fmt.Errorf("%s: contract table has unknown type %s", readmeRel, row.typ)
		}
	}
	var missing []string
	for typ := range allowed {
		if !got[typ] {
			missing = append(missing, typ)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		return fmt.Errorf("%s: contract table is missing rows for %s; add a row with 分组/职责/选型判据 then rerun", readmeRel, strings.Join(missing, ", "))
	}
	return nil
}

func renderTable(root string, rows []tableRow, src *sources) (string, error) {
	dataTypes, err := readYAML(filepath.Join(root, "contracts/data/types.yaml"))
	if err != nil {
		return "", err
	}
	lines := []string{
		"| 分组 | 契约类型 | 实例位置 | 职责 | 选型判据 | 必填领域字段 | 生成命令 | 规则测试 | 禁止事项 |",
		"|---|---|---|---|---|---|---|---|---|",
	}
	for _, row := range rows {
		metaID := metaIDFor(row.typ)
		doc, ok := src.meta[metaID]
		if !ok {
			return "", fmt.Errorf("%s: no _meta document for type %s", row.typ, row.typ)
		}
		path, err := contractPath(row.typ, doc)
		if err != nil {
			return "", err
		}
		fields := requiredFields(row.typ, doc.doc)
		gen, test := renderEvidence(row.typ, metaID, src.aggregates[metaID])
		doNot := stringList(doc.doc["do_not"])
		if row.typ == "data.types" {
			doNot = stringList(dataTypes["do_not"])
		}
		link := contractLink(row.typ, doc)
		lines = append(lines, fmt.Sprintf("| %s | [`%s`](%s) | `%s` | %s | %s | %s | %s | %s | %s |",
			row.group, row.typ, link, path, row.responsibility, row.selection,
			fields, gen, test, strings.Join(doNot, "<br>")))
	}
	return strings.Join(lines, "\n"), nil
}

func metaIDFor(typ string) string {
	if strings.HasPrefix(typ, "meta.") {
		return typ
	}
	if typ == "data.types" {
		return "meta.types"
	}
	return "meta." + typ
}

func contractPath(typ string, doc metaFile) (string, error) {
	if strings.HasPrefix(typ, "meta.") {
		return doc.rel, nil
	}
	targets, _ := doc.doc["targets"].(map[string]any)
	dir, _ := targets["dir"].(string)
	glob, _ := targets["glob"].(string)
	if dir == "" || glob == "" {
		return "", fmt.Errorf("%s: missing targets.dir/glob", doc.id)
	}
	path := dir + "/" + glob
	if !strings.HasPrefix(path, "contracts/") {
		path = "contracts/" + path
	}
	return path, nil
}

func contractLink(typ string, doc metaFile) string {
	if typ == "data.types" {
		return "data/types.yaml"
	}
	if strings.HasPrefix(typ, "meta.") {
		return strings.TrimPrefix(doc.rel, "contracts/")
	}
	return "_meta/" + typ + ".yaml"
}

func requiredFields(typ string, doc map[string]any) string {
	if typ == "data.types" {
		return "`customs`"
	}
	var fields []string
	for _, raw := range asList(doc["fields"]) {
		field, _ := raw.(map[string]any)
		if field == nil {
			continue
		}
		required, _ := field["required"].(bool)
		name, _ := field["name"].(string)
		if !required || name == "" || commonFields[name] {
			continue
		}
		fields = append(fields, "`"+name+"`")
	}
	if len(fields) == 0 {
		return "—"
	}
	return strings.Join(fields, ", ")
}

func renderEvidence(typ, metaID string, agg *aggregate) (string, string) {
	gen, test := "—", "—"
	if agg != nil {
		if len(agg.gens) > 0 {
			values := make([]string, 0, len(agg.gens))
			for value := range agg.gens {
				values = append(values, "`"+value+"`")
			}
			sort.Strings(values)
			gen = strings.Join(values, "<br>")
		}
		if len(agg.tests) > 0 {
			values := make([]string, 0, len(agg.tests))
			for value := range agg.tests {
				values = append(values, "`"+value+"`")
			}
			sort.Strings(values)
			test = strings.Join(values, "<br>")
		}
	}
	if typ == "meta.index" {
		test = "`index_test.go`"
	}
	return gen, test
}

func readYAML(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return doc, nil
}

func asList(v any) []any {
	list, _ := v.([]any)
	return list
}

func stringList(v any) []string {
	out := make([]string, 0)
	for _, raw := range asList(v) {
		if s, ok := raw.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}
