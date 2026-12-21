package graph

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

// QueryTableFields 是某个查询的一行；Tables 与 queries[].tables 按顺序对齐。
type QueryTableFields struct {
	ID       string
	Tables   []QueryTableFieldsEntry
	IndexRef []QueryIndexRefFields
}

// QueryIndexRefFields 是 queries[].index_ref 的一项：索引 ID 与完整索引列。
type QueryIndexRefFields struct {
	Index   string
	Columns []string
}

// QueryTableFieldsEntry 记录 kind=delete/update 时 gen-graph 写回的派生字段。
type QueryTableFieldsEntry struct {
	Kind           string
	References     []string
	Redundancy     []string
	EmitRedundancy bool
}

type textLineReplacement struct {
	start int
	end   int
	block []string
}

// transformQueryTableFields 按 YAML 语义改写 queries[].tables[].references/redundancy
// 与 queries[].index_ref[].columns；值已正确时不改动任何排版。
func transformQueryTableFields(src []byte, fields []QueryTableFields) ([]byte, bool, error) {
	var nodeDoc yaml.Node
	if err := yaml.Unmarshal(src, &nodeDoc); err != nil {
		return nil, false, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, false, err
	}
	if len(nodeDoc.Content) == 0 {
		return nil, false, fmt.Errorf("empty document")
	}
	root := nodeDoc.Content[0]
	_, seqEnd, seq, ok := topLevelNode(root, "queries", totalLines(src))
	if !ok || seq.Kind != yaml.SequenceNode {
		return nil, false, fmt.Errorf("queries must be a list")
	}
	if len(seq.Content) != len(fields) {
		return nil, false, fmt.Errorf("query count %d does not match derived query count %d", len(seq.Content), len(fields))
	}
	rawQueries := asList(doc["queries"])
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	var repls []textLineReplacement
	for bi, item := range seq.Content {
		if item.Kind != yaml.MappingNode {
			return nil, false, fmt.Errorf("queries[%d] must be a mapping", bi)
		}
		if bi >= len(rawQueries) {
			return nil, false, fmt.Errorf("queries[%d] missing from YAML document", bi)
		}
		qDoc, _ := asMap(rawQueries[bi])
		qid, _ := qDoc["id"].(string)
		if qid != fields[bi].ID {
			return nil, false, fmt.Errorf("query id %s does not align with %s", qid, fields[bi].ID)
		}
		itemEnd := seqEnd
		if bi+1 < len(seq.Content) {
			if next := seq.Content[bi+1].Line; next > item.Line {
				itemEnd = next
			}
		}

		needIndexRewrite, err := validateQueryIndexRefs(qid, qDoc, fields[bi].IndexRef)
		if err != nil {
			return nil, false, err
		}
		if needIndexRewrite {
			start, boundary, ok := mappingKeyBoundary(item, "index_ref", itemEnd)
			if !ok {
				return nil, false, fmt.Errorf("query %s: index_ref is missing", qid)
			}
			end := trimTrailingBlankComments(lines, start, boundary)
			indentLine := lines[start-1]
			indent := indentLine[:lineIndent(indentLine)]
			block := renderQueryIndexRefBlock(indent, fields[bi].IndexRef)
			repls = append(repls, textLineReplacement{start: start, end: end, block: block})
		}

		tablesNode, ok := mappingValueNode(item, "tables")
		if !ok || tablesNode.Kind != yaml.SequenceNode {
			return nil, false, fmt.Errorf("query %s: tables must be a list", qid)
		}
		rawTables := asList(qDoc["tables"])
		if len(tablesNode.Content) != len(fields[bi].Tables) || len(rawTables) != len(fields[bi].Tables) {
			return nil, false, fmt.Errorf("query %s: tables has %d entries, derived %d", qid, len(tablesNode.Content), len(fields[bi].Tables))
		}
		_, tablesBoundary, ok := mappingKeyBoundary(item, "tables", itemEnd)
		if !ok {
			return nil, false, fmt.Errorf("query %s: tables is missing", qid)
		}
		for ti, tableNode := range tablesNode.Content {
			if tableNode.Kind != yaml.MappingNode {
				return nil, false, fmt.Errorf("query %s: tables[%d] must be a mapping", qid, ti)
			}
			tm, _ := asMap(rawTables[ti])
			stale, err := validateQueryTableEntry(qid, ti, tm, fields[bi].Tables[ti])
			if err != nil {
				return nil, false, err
			}
			if !stale {
				continue
			}
			start := tableNode.Line
			if start < 1 || start > len(lines) {
				return nil, false, fmt.Errorf("query %s: tables[%d] has invalid start line %d", qid, ti, start)
			}
			boundary := tablesBoundary
			if ti+1 < len(tablesNode.Content) {
				boundary = tablesNode.Content[ti+1].Line
			}
			end := trimTrailingBlankComments(lines, start, boundary)
			if end <= start {
				end = start + 1
			}
			line := canonicalQueryTableLine(lines[start-1], tm, fields[bi].Tables[ti])
			repls = append(repls, textLineReplacement{start: start, end: end, block: []string{line}})
		}
	}
	if len(repls) == 0 {
		return src, false, nil
	}
	sort.Slice(repls, func(i, j int) bool {
		if repls[i].start == repls[j].start {
			return repls[i].end > repls[j].end
		}
		return repls[i].start > repls[j].start
	})
	for _, r := range repls {
		if r.start < 1 || r.end <= r.start || r.end > len(lines)+1 {
			return nil, false, fmt.Errorf("invalid replacement range [%d,%d)", r.start, r.end)
		}
		next := make([]string, 0, len(lines)-(r.end-r.start)+len(r.block))
		next = append(next, lines[:r.start-1]...)
		next = append(next, r.block...)
		next = append(next, lines[r.end-1:]...)
		lines = next
	}
	out := []byte(strings.Join(lines, "\n") + "\n")
	if string(out) == string(src) {
		return src, false, nil
	}
	return out, true, nil
}

func mappingValueNode(m *yaml.Node, key string) (*yaml.Node, bool) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1], true
		}
	}
	return nil, false
}

// trimTrailingBlankComments 从边界向前裁掉空行与纯注释行，保留它们本身不被重写。
func trimTrailingBlankComments(lines []string, start, boundary int) int {
	end := boundary
	if end > len(lines)+1 {
		end = len(lines) + 1
	}
	for end > start && end-2 < len(lines) {
		text := strings.TrimSpace(lines[end-2])
		if text == "" || strings.HasPrefix(text, "#") {
			end--
			continue
		}
		break
	}
	return end
}

func renderQueryIndexRefBlock(indent string, refs []QueryIndexRefFields) []string {
	block := []string{indent + "index_ref:"}
	for _, ref := range refs {
		block = append(block, fmt.Sprintf("%s  - { index: %s, columns: %s }", indent, ref.Index, renderFlowList(ref.Columns)))
	}
	return block
}

// validateQueryIndexRefs 按语义比较 queries[].index_ref 与派生值，不依赖单行 flow 排版。
// 返回 true 表示 index 对齐但 columns 需要生成器重写。
func validateQueryIndexRefs(queryID string, q map[string]any, want []QueryIndexRefFields) (bool, error) {
	raw, present := q["index_ref"]
	if !present {
		if len(want) == 0 {
			return false, nil
		}
		return false, fmt.Errorf("query %s: index_ref is missing; derived %d entries", queryID, len(want))
	}
	refs, ok := raw.([]any)
	if !ok {
		return false, fmt.Errorf("query %s: index_ref must be a list, block or flow style is accepted", queryID)
	}
	if len(refs) != len(want) {
		return false, fmt.Errorf("query %s: index_ref has %d entries, derived %d", queryID, len(refs), len(want))
	}
	needRewrite := false
	for i, rawRef := range refs {
		ref, ok := asMap(rawRef)
		if !ok {
			return false, fmt.Errorf("query %s: index_ref[%d] must be a mapping", queryID, i)
		}
		index, _ := ref["index"].(string)
		if index != want[i].Index {
			return false, fmt.Errorf("query %s: index_ref[%d] index %q does not align with %q", queryID, i, index, want[i].Index)
		}
		if !sameLines(stringList(ref["columns"]), want[i].Columns) {
			needRewrite = true
		}
	}
	return needRewrite, nil
}

// validateQueryTableEntry 比较 tables[] 条目的生成字段：references 仅 delete 存在，
// redundancy 仅 update 命中冗余组时存在；其他情况下出现即视为漂移。
func validateQueryTableEntry(queryID string, ti int, tm map[string]any, want QueryTableFieldsEntry) (bool, error) {
	kind := stringValue(tm["kind"])
	if kind != want.Kind {
		return false, fmt.Errorf("query %s: tables[%d] kind %q does not align with %q", queryID, ti, kind, want.Kind)
	}
	refsRaw, refsPresent := tm["references"]
	redRaw, redPresent := tm["redundancy"]
	refs := stringList(refsRaw)
	red := stringList(redRaw)
	stale := false
	switch want.Kind {
	case "delete":
		if !refsPresent || !sameLines(refs, want.References) {
			stale = true
		}
		if redPresent {
			stale = true
		}
	default:
		if refsPresent {
			stale = true
		}
		if want.Kind == "update" && want.EmitRedundancy {
			if !redPresent || !sameLines(red, want.Redundancy) {
				stale = true
			}
		} else if redPresent {
			stale = true
		}
	}
	return stale, nil
}

func canonicalQueryTableLine(original string, tm map[string]any, entry QueryTableFieldsEntry) string {
	indent := ""
	if i := strings.Index(original, "-"); i >= 0 {
		indent = original[:i]
	}
	table := stringValue(tm["table"])
	kind := stringValue(tm["kind"])
	columns := stringList(tm["columns"])
	line := fmt.Sprintf("%s- { table: %s, kind: %s, columns: %s", indent, table, kind, renderFlowList(columns))
	if join := stringValue(tm["join"]); join != "" {
		line += ", join: " + join
	}
	switch entry.Kind {
	case "delete":
		line += ", references: " + renderFlowList(entry.References)
	case "update":
		if entry.EmitRedundancy {
			line += ", redundancy: " + renderFlowList(entry.Redundancy)
		}
	}
	return line + " }"
}

func syncQueryTableFieldsFile(path string, fields []QueryTableFields) (bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	out, changed, err := transformQueryTableFields(src, fields)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	if !changed {
		return false, nil
	}
	return true, writeAtomic(path, out)
}

func queryTableFieldsDrift(path, file string, fields []QueryTableFields) (string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	_, changed, err := transformQueryTableFields(src, fields)
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}
	if changed {
		return fmt.Sprintf("%s: query tables[].references/redundancy or index_ref.columns is stale; run make gen-graph", file), nil
	}
	return "", nil
}
