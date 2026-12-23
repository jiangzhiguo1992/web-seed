package yamlstyle

import (
	"bytes"
	"regexp"
	"strings"
)

var (
	topLevelKeyRE = regexp.MustCompile(`^([A-Za-z0-9_]+):`)
	mapEntryRE    = regexp.MustCompile(`^  _?[a-z][A-Za-z0-9_]*:\s*$`)
	flowItemRE    = regexp.MustCompile(`^  - id:`)
)

// SpaceFlowCollections 在引号与注释之外为 flow 映射/序列补上容器内空格：
// {a: b} → { a: b }，[a, b] → [ a, b ]；空容器保持 [ ] / { }。
func SpaceFlowCollections(src []byte) []byte {
	out := make([]byte, 0, len(src)+16)
	inSingle, inDouble, escaped := false, false, false
	var stack []byte
	prevSig := func(i int) byte {
		for j := i - 1; j >= 0; j-- {
			switch src[j] {
			case ' ', '\t', '\n', '\r':
				continue
			}
			return src[j]
		}
		return 0
	}
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inSingle {
			out = append(out, ch)
			if ch == '\'' {
				if i+1 < len(src) && src[i+1] == '\'' {
					out = append(out, src[i+1])
					i++
				} else {
					inSingle = false
				}
			}
			continue
		}
		if inDouble {
			out = append(out, ch)
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inDouble = false
			}
			continue
		}
		if ch == '\'' {
			inSingle = true
			out = append(out, ch)
			continue
		}
		if ch == '"' {
			inDouble = true
			out = append(out, ch)
			continue
		}
		if ch == '#' && (i == 0 || src[i-1] == ' ' || src[i-1] == '\t' || src[i-1] == '\n') {
			j := i
			for j < len(src) && src[j] != '\n' {
				j++
			}
			out = append(out, src[i:j]...)
			i = j - 1
			continue
		}
		if ch == '{' || ch == '[' {
			if isStructuralFlowOpen(prevSig(i)) {
				closeCh := byte('}')
				if ch == '[' {
					closeCh = ']'
				}
				if i+1 < len(src) && src[i+1] == closeCh {
					out = append(out, ch, ' ', closeCh)
					i++
					continue
				}
				stack = append(stack, ch)
				out = append(out, ch)
				if i+1 < len(src) {
					next := src[i+1]
					if next != ' ' && next != '\t' && next != '\n' && next != '\r' {
						out = append(out, ' ')
					}
				}
				continue
			}
		}
		if (ch == '}' || ch == ']') && len(stack) > 0 && ((stack[len(stack)-1] == '{' && ch == '}') || (stack[len(stack)-1] == '[' && ch == ']')) {
			stack = stack[:len(stack)-1]
			if len(out) > 0 && out[len(out)-1] != ' ' && out[len(out)-1] != '\n' && out[len(out)-1] != '\t' && out[len(out)-1] != '[' && out[len(out)-1] != '{' {
				out = append(out, ' ')
			}
			out = append(out, ch)
			continue
		}
		out = append(out, ch)
	}
	return out
}

func isStructuralFlowOpen(prev byte) bool {
	switch prev {
	case 0, ':', ',', '[', '{', '-':
		return true
	}
	return false
}

// FeatureSectionSpacing 恢复 feature 契约的区块空行：顶层 info/ui/sources/actions/
// operations/rules 前留空行，actions 的具名动作之间留空行，flow operations 之间留空行。
func FeatureSectionSpacing(src []byte) []byte {
	lines := strings.Split(string(src), "\n")
	out := make([]string, 0, len(lines)+16)
	section := ""
	entrySeen := false
	addBlank := func() {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
	}
	for _, line := range lines {
		if m := topLevelKeyRE.FindStringSubmatch(line); m != nil {
			key := m[1]
			if key == "info" || key == "ui" || key == "sources" || key == "actions" || key == "operations" || key == "rules" {
				addBlank()
			}
			section = key
			entrySeen = false
			out = append(out, line)
			continue
		}
		if section == "actions" && mapEntryRE.MatchString(line) {
			if entrySeen {
				addBlank()
			}
			entrySeen = true
		}
		if section == "operations" && flowItemRE.MatchString(line) {
			if entrySeen {
				addBlank()
			}
			entrySeen = true
		}
		out = append(out, line)
	}
	res := strings.Join(out, "\n")
	if bytes.HasSuffix(src, []byte("\n")) && !strings.HasSuffix(res, "\n") {
		res += "\n"
	}
	return []byte(res)
}

// FeatureDocument 将 yaml 编码结果规范为 feature 契约的既有版式。
func FeatureDocument(src []byte) []byte {
	return FeatureSectionSpacing(SpaceFlowCollections(src))
}
