package graph

import (
	"fmt"
	"os"
	"regexp"
	"strings"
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

var (
	queryItemLineRe     = regexp.MustCompile(`^  - id: ([a-z][a-z0-9_]*)\s*$`)
	queryTableLineRe    = regexp.MustCompile(`^\s*- \{ ?table: .*\}\s*$`)
	generatedListRe     = regexp.MustCompile(`, (references|redundancy): \[[^\]]*\]`)
	queryIndexRefLineRe = regexp.MustCompile(`^(\s*- \{ ?index: )([^,]+)(, columns: )\[[^\]]*\]( ?\}\s*)$`)
)

func renderFlowValueList(values []string) string {
	if len(values) == 0 {
		return "[ ]"
	}
	return "[ " + strings.Join(values, ", ") + " ]"
}

// transformQueryTableFields 在内存中改写查询文件的 tables[].references / tables[].redundancy；
// 返回改写后的内容与是否发生变化。
func transformQueryTableFields(src []byte, fields []QueryTableFields) ([]byte, bool, error) {
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	// 定位 queries: 段内的查询块。
	type block struct {
		start int // 0-based line index of "  - id:"
		end   int // exclusive
		id    string
	}
	var blocks []block
	inQueries := false
	for i, line := range lines {
		if strings.TrimRight(line, " ") == "queries:" {
			inQueries = true
			continue
		}
		if !inQueries {
			continue
		}
		if m := queryItemLineRe.FindStringSubmatch(line); m != nil {
			if len(blocks) > 0 {
				blocks[len(blocks)-1].end = i
			}
			blocks = append(blocks, block{start: i, end: len(lines), id: m[1]})
		}
	}
	if len(blocks) != len(fields) {
		return nil, false, fmt.Errorf("query count %d does not match derived query count %d", len(blocks), len(fields))
	}
	out := append([]string{}, lines...)
	changed := false
	for bi, b := range blocks {
		field := fields[bi]
		if field.ID != b.id {
			return nil, false, fmt.Errorf("query id %s does not align with %s", b.id, field.ID)
		}
		tableIdx := 0
		for li := b.start; li < b.end; li++ {
			if !queryTableLineRe.MatchString(out[li]) {
				continue
			}
			if tableIdx >= len(field.Tables) {
				return nil, false, fmt.Errorf("query %s has more table entries than derived", b.id)
			}
			entry := field.Tables[tableIdx]
			tableIdx++
			newLine, err := rewriteQueryTableLine(out[li], entry)
			if err != nil {
				return nil, false, fmt.Errorf("query %s: %w", b.id, err)
			}
			if newLine != out[li] {
				out[li] = newLine
				changed = true
			}
		}
		if tableIdx != len(field.Tables) {
			return nil, false, fmt.Errorf("query %s has %d table entries, derived %d", b.id, tableIdx, len(field.Tables))
		}
		refIdx := 0
		for li := b.start; li < b.end; li++ {
			m := queryIndexRefLineRe.FindStringSubmatch(out[li])
			if m == nil {
				continue
			}
			if refIdx >= len(field.IndexRef) {
				return nil, false, fmt.Errorf("query %s has more index_ref entries than derived", b.id)
			}
			ref := field.IndexRef[refIdx]
			refIdx++
			if strings.TrimSpace(m[2]) != ref.Index {
				return nil, false, fmt.Errorf("query %s index_ref %s does not align with %s", b.id, strings.TrimSpace(m[2]), ref.Index)
			}
			cols := "[ ]"
			if len(ref.Columns) > 0 {
				cols = "[ " + strings.Join(ref.Columns, ", ") + " ]"
			}
			newLine := m[1] + m[2] + m[3] + cols + m[4]
			if newLine != out[li] {
				out[li] = newLine
				changed = true
			}
		}
		if refIdx != len(field.IndexRef) {
			return nil, false, fmt.Errorf("query %s has %d index_ref entries, derived %d", b.id, refIdx, len(field.IndexRef))
		}
	}
	if !changed {
		return src, false, nil
	}
	return []byte(strings.Join(out, "\n") + "\n"), true, nil
}

func rewriteQueryTableLine(line string, entry QueryTableFieldsEntry) (string, error) {
	original := strings.TrimSuffix(line, "\n")
	body := generatedListRe.ReplaceAllString(original, "")
	body = strings.TrimRight(body, " ")
	if !strings.HasSuffix(body, "}") {
		return line, fmt.Errorf("table line must end with '}': %s", line)
	}
	add := ""
	switch entry.Kind {
	case "delete":
		add = ", references: " + renderFlowValueList(entry.References)
	case "update":
		if entry.EmitRedundancy {
			add = ", redundancy: " + renderFlowValueList(entry.Redundancy)
		}
	}
	if add == "" && body == original {
		return original, nil
	}
	prefix := strings.TrimRight(strings.TrimSuffix(body, "}"), " ")
	return prefix + add + " }", nil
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
