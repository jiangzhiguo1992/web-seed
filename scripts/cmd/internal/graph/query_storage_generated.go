package graph

import (
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/yourorg/web-seed/scripts/cmd/internal/yamlstyle"
)

// QueryStorageFields 是某个查询的生成 archive/caches 字段。
// 字段仅在需要时生成：未读取归档源表 / 未命中缓存表时省略。
type QueryStorageFields struct {
	ID      string
	Archive []string
	Caches  []string
}

type queryStorageActual struct {
	archive        []string
	archivePresent bool
	caches         []string
	cachesPresent  bool
}

func queryStorageActuals(doc map[string]any) []queryStorageActual {
	var out []queryStorageActual
	for _, raw := range asList(doc["queries"]) {
		m, _ := asMap(raw)
		archive, archivePresent := m["archive"]
		caches, cachesPresent := m["caches"]
		out = append(out, queryStorageActual{
			archive:        stringList(archive),
			archivePresent: archivePresent,
			caches:         stringList(caches),
			cachesPresent:  cachesPresent,
		})
	}
	return out
}

func sameOrderedStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func queryStorageFieldMatches(present bool, got []string, want []string) bool {
	if len(want) == 0 {
		return !present
	}
	return present && sameOrderedStrings(got, want)
}

func queryStorageFieldsUpToDate(actuals []queryStorageActual, fields []QueryStorageFields) bool {
	if len(actuals) != len(fields) {
		return false
	}
	for i, want := range fields {
		if !queryStorageFieldMatches(actuals[i].archivePresent, actuals[i].archive, want.Archive) ||
			!queryStorageFieldMatches(actuals[i].cachesPresent, actuals[i].caches, want.Caches) {
			return false
		}
	}
	return true
}

// applyQueryStorageList 在 queries[itemIndex] 内写入或移除可选的 archive/caches 列表。
func applyQueryStorageList(src []byte, itemIndex int, field, afterKey string, values []string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, fmt.Errorf("empty document")
	}
	root := doc.Content[0]
	_, seqEnd, seq, ok := topLevelNode(root, "queries", totalLines(src))
	if !ok || seq.Kind != yaml.SequenceNode || itemIndex >= len(seq.Content) {
		return nil, fmt.Errorf("missing queries[%d]", itemIndex)
	}
	item := seq.Content[itemIndex]
	if item.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("queries[%d] must be a mapping", itemIndex)
	}
	itemEnd := seqEnd
	if itemIndex+1 < len(seq.Content) {
		if next := seq.Content[itemIndex+1].Line; next > item.Line {
			itemEnd = next
		}
	}
	start, end, found := mappingKeyRange(item, field, itemEnd)
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	if len(values) == 0 {
		if !found {
			return src, nil
		}
		return yamlstyle.SpaceEmptyCollections(replaceLines(lines, start, end, nil)), nil
	}
	block := renderListBlock("    ", field, values)
	if found {
		return yamlstyle.SpaceEmptyCollections(replaceLines(lines, start, end, block)), nil
	}
	return yamlstyle.SpaceEmptyCollections(insertLines(lines, mappingInsertLine(item, afterKey, itemEnd), block)), nil
}

// syncQueryStorageFieldsFile 把 queries[].archive/caches 写回查询文件。
func syncQueryStorageFieldsFile(path string, fields []QueryStorageFields) (bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	doc, err := loadYAML(path)
	if err != nil {
		return false, err
	}
	if queryStorageFieldsUpToDate(queryStorageActuals(doc), fields) {
		return false, nil
	}
	out := src
	for i, field := range fields {
		out, err = applyQueryStorageList(out, i, "archive", "tables", field.Archive)
		if err != nil {
			return false, fmt.Errorf("%s: %w", path, err)
		}
		out, err = applyQueryStorageList(out, i, "caches", "archive", field.Caches)
		if err != nil {
			return false, fmt.Errorf("%s: %w", path, err)
		}
	}
	if string(out) == string(src) {
		return false, nil
	}
	return true, writeAtomic(path, out)
}

// queryStorageDrift 比较查询文件的 archive/caches 与期望生成值。
func queryStorageDrift(path, file string, fields []QueryStorageFields) (string, error) {
	doc, err := loadYAML(path)
	if err != nil {
		return "", err
	}
	actuals := queryStorageActuals(doc)
	if len(actuals) != len(fields) {
		return fmt.Sprintf("%s: query count changed, run make gen-graph", file), nil
	}
	for i, want := range fields {
		if !queryStorageFieldMatches(actuals[i].archivePresent, actuals[i].archive, want.Archive) {
			return fmt.Sprintf("%s: query %s archive is stale; run make gen-graph", file, want.ID), nil
		}
		if !queryStorageFieldMatches(actuals[i].cachesPresent, actuals[i].caches, want.Caches) {
			return fmt.Sprintf("%s: query %s caches is stale; run make gen-graph", file, want.ID), nil
		}
	}
	return "", nil
}
