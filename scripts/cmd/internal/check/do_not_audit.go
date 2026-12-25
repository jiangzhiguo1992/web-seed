package check

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"
)

const (
	// DefaultDoNotThreshold 是跨作用域 do_not 近似重复提示的默认 LCS 相似度阈值。
	DefaultDoNotThreshold = 0.60
	// doNotContainmentThreshold 用于识别“短句被整段复制进长句”的场景，避免只按双向长度比例低估。
	doNotContainmentThreshold = 0.85
	doNotContainmentMinRunes  = 20
	// doNotMinNearRunes 过滤过短文本，避免“只增不改”之类短句因偶然重合产生提示。
	doNotMinNearRunes = 12
)

var doNotCategoryPrefixes = []struct {
	category string
	prefix   string
}{
	{"设计", "[设计] "},
	{"流程", "[流程] "},
	{"安全", "[安全] "},
}

// doNotCategoryFor 解析 _meta.do_not 的分类前缀，返回分类和去掉前缀后的正文。
func doNotCategoryFor(text string) (string, string, bool) {
	if text != strings.TrimSpace(text) {
		return "", "", false
	}
	for _, item := range doNotCategoryPrefixes {
		if !strings.HasPrefix(text, item.prefix) {
			continue
		}
		body := strings.TrimSpace(strings.TrimPrefix(text, item.prefix))
		if body == "" {
			return "", "", false
		}
		return item.category, body, true
	}
	return "", "", false
}

// normalizeDoNotText 把文案归一为只含小写字母/数字/汉字的文本，用于重复比较。
func normalizeDoNotText(text string) string {
	s := strings.TrimSpace(text)
	for _, item := range doNotCategoryPrefixes {
		if strings.HasPrefix(s, item.prefix) {
			s = strings.TrimPrefix(s, item.prefix)
			break
		}
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

type doNotAuditEntry struct {
	DoNotEntry
	norm []rune
}

// DoNotEntry 是一条供审查的 do_not 文本。
type DoNotEntry struct {
	File     string
	Scope    string
	Category string
	Text     string
}

// DoNotHint 是两条跨作用域 do_not 的近似重复提示。
type DoNotHint struct {
	Similarity float64
	Kind       string // "lcs" 或 "containment"
	Left       DoNotEntry
	Right      DoNotEntry
}

// DoNotAudit 是一次 do_not 分类与近似重复审查的结果。
type DoNotAudit struct {
	MetaCount                int
	InstanceCount            int
	ReadmeCount              int
	ByCategory               map[string]int
	Threshold                float64
	IncludeSameScopeInstance bool
	Hints                    []DoNotHint
}

func loadDoNotEntries(root string) ([]doNotAuditEntry, error) {
	var out []doNotAuditEntry
	for _, file := range walkYAML(root, "contracts") {
		rel := filepath.ToSlash(relPath(root, file))
		body, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal(body, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		raw, ok := doc["do_not"]
		if !ok {
			continue
		}
		list, ok := raw.([]any)
		if !ok {
			continue
		}
		scope := "instance"
		if strings.HasPrefix(rel, "contracts/_meta/") {
			scope = "meta"
		}
		for _, item := range list {
			text, ok := item.(string)
			if !ok {
				continue
			}
			text = strings.TrimSpace(text)
			if text == "" {
				continue
			}
			category := ""
			if scope == "meta" {
				if cat, _, ok := doNotCategoryFor(text); ok {
					category = cat
				} else {
					category = "未分类"
				}
			}
			out = append(out, doNotAuditEntry{
				DoNotEntry: DoNotEntry{File: rel, Scope: scope, Category: category, Text: text},
				norm:       []rune(normalizeDoNotText(text)),
			})
		}
	}
	return out, nil
}

func loadReadmeGuidanceEntries(root string) ([]doNotAuditEntry, error) {
	body, err := os.ReadFile(filepath.Join(root, "contracts", "README.md"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []doNotAuditEntry
	for i, line := range strings.Split(string(body), "\n") {
		s := strings.TrimSpace(line)
		if !strings.HasPrefix(s, "- ") {
			continue
		}
		text := strings.TrimSpace(strings.TrimPrefix(s, "- "))
		if text == "" {
			continue
		}
		out = append(out, doNotAuditEntry{
			DoNotEntry: DoNotEntry{
				File:  fmt.Sprintf("contracts/README.md:%d", i+1),
				Scope: "readme",
				Text:  text,
			},
			norm: []rune(normalizeDoNotText(text)),
		})
	}
	return out, nil
}

func doNotLCSLengthRunes(left, right []rune) int {
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	// 以短序列为列，减少 DP 内存。
	short, long := left, right
	if len(short) > len(long) {
		short, long = long, short
	}
	prev := make([]int, len(short)+1)
	cur := make([]int, len(short)+1)
	for _, lr := range long {
		for i := range cur {
			cur[i] = 0
		}
		for j, sr := range short {
			if lr == sr {
				cur[j+1] = prev[j] + 1
			} else if prev[j+1] >= cur[j] {
				cur[j+1] = prev[j+1]
			} else {
				cur[j+1] = cur[j]
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(short)]
}

func doNotSimilarityRunes(left, right []rune) float64 {
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	if string(left) == string(right) {
		return 1
	}
	return 2 * float64(doNotLCSLengthRunes(left, right)) / float64(len(left)+len(right))
}

func comparableDoNotScopes(a, b doNotAuditEntry, includeSameScopeInstances bool) bool {
	if a.File == b.File {
		return false
	}
	if a.Scope == "readme" && b.Scope == "readme" {
		return false
	}
	if a.Scope == "instance" && b.Scope == "instance" {
		return includeSameScopeInstances
	}
	return true
}

// AuditDoNot 统计 _meta.do_not 分类，并对跨 _meta、实例与 README 的近似重复输出提示。
func AuditDoNot(root string, threshold float64, includeSameScopeInstances bool) (*DoNotAudit, error) {
	if threshold <= 0 || threshold > 1 {
		return nil, fmt.Errorf("near-duplicate threshold must be in (0, 1]")
	}
	entries, err := loadDoNotEntries(root)
	if err != nil {
		return nil, err
	}
	guidance, err := loadReadmeGuidanceEntries(root)
	if err != nil {
		return nil, err
	}
	res := &DoNotAudit{
		ByCategory:               map[string]int{},
		Threshold:                threshold,
		IncludeSameScopeInstance: includeSameScopeInstances,
	}
	for _, e := range entries {
		if e.Scope == "meta" {
			res.MetaCount++
			res.ByCategory[e.Category]++
		} else {
			res.InstanceCount++
		}
	}
	res.ReadmeCount = len(guidance)
	all := make([]doNotAuditEntry, 0, len(entries)+len(guidance))
	all = append(all, entries...)
	all = append(all, guidance...)
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			a, b := all[i], all[j]
			if !comparableDoNotScopes(a, b, includeSameScopeInstances) {
				continue
			}
			if len(a.norm) == 0 || len(b.norm) == 0 {
				continue
			}
			minLen := minInt(len(a.norm), len(b.norm))
			if minLen < doNotMinNearRunes {
				continue
			}
			sumLen := len(a.norm) + len(b.norm)
			maxRatio := 2 * float64(minLen) / float64(sumLen)
			if maxRatio < threshold && minLen < doNotContainmentMinRunes {
				continue
			}
			lcs := doNotLCSLengthRunes(a.norm, b.norm)
			if ratio := 2 * float64(lcs) / float64(sumLen); ratio >= threshold {
				res.Hints = append(res.Hints, DoNotHint{Similarity: ratio, Kind: "lcs", Left: a.DoNotEntry, Right: b.DoNotEntry})
				continue
			}
			if minLen >= doNotContainmentMinRunes {
				if containment := float64(lcs) / float64(minLen); containment >= doNotContainmentThreshold {
					res.Hints = append(res.Hints, DoNotHint{Similarity: containment, Kind: "containment", Left: a.DoNotEntry, Right: b.DoNotEntry})
				}
			}
		}
	}
	sort.SliceStable(res.Hints, func(i, j int) bool {
		if res.Hints[i].Similarity != res.Hints[j].Similarity {
			return res.Hints[i].Similarity > res.Hints[j].Similarity
		}
		if res.Hints[i].Left.File != res.Hints[j].Left.File {
			return res.Hints[i].Left.File < res.Hints[j].Left.File
		}
		return res.Hints[i].Left.Text < res.Hints[j].Left.Text
	})
	return res, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
