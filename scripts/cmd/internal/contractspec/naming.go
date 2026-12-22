// naming.go 提供仅存的大小写转换：Go 名称到 JSON/派生 snake_case，以及脚手架/归属名归一的 lowerCamel。
package contractspec

import "strings"

// SnakeCase 把 Go 标识符转换为 snake_case；用于实体默认 json_name 与 lifecycle subject id。
// 例：ID→id、OwnID→own_id、userID→user_id、TLD→tld、GetAccount→get_account。
func SnakeCase(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				prev := rs[i-1]
				if (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9') {
					b.WriteByte('_')
				}
			}
			b.WriteRune(r + ('a' - 'A'))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// QueryID 由查询文件 ID 与 item id 派生 query 项 ID；id 为空时返回空。
func QueryID(fileID, id string) string {
	if fileID == "" || id == "" {
		return ""
	}
	return fileID + ".queries." + id
}

// LowerCamel 把 snake_case / wire 名称归一为 Go/TS lowerCamelCase，并保留 id/url/http 等常见缩写。
func LowerCamel(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	parts := strings.Split(SnakeCase(name), "_")
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	out := parts[0]
	for _, p := range parts[1:] {
		if p == "" {
			continue
		}
		switch p {
		case "id", "ids", "url", "urls", "ip", "http", "api", "json", "sql":
			out += strings.ToUpper(p)
		default:
			out += strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return out
}

// Pascal 把 snake_case 或以大写开头的标识符按段首字母大写归一；保留已有大小写。
func Pascal(name string) string {
	if name == "" {
		return ""
	}
	parts := strings.Split(name, "_")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, "")
}
