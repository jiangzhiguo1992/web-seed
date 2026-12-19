// Package yamlstyle 处理生成器写出的 YAML 展示格式。
package yamlstyle

// SpaceEmptyCollections 将引号与注释之外的空 flow 容器规范为 YAML 仓内格式：
// [] → [ ]，{} → { }。语义不变，只影响可读性。
func SpaceEmptyCollections(src []byte) []byte {
	out := make([]byte, 0, len(src)+8)
	inSingle, inDouble, escaped := false, false, false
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
			// 注释到行尾原样复制。
			j := i
			for j < len(src) && src[j] != '\n' {
				j++
			}
			out = append(out, src[i:j]...)
			i = j - 1
			continue
		}
		if ch == '[' && i+1 < len(src) && src[i+1] == ']' {
			out = append(out, '[', ' ', ']')
			i++
			continue
		}
		if ch == '{' && i+1 < len(src) && src[i+1] == '}' {
			out = append(out, '{', ' ', '}')
			i++
			continue
		}
		out = append(out, ch)
	}
	return out
}
