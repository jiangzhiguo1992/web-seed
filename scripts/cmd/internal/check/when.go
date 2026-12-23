package check

import (
	"fmt"
	"strconv"
	"strings"
)

type whenPathSegment struct {
	name     string
	index    int
	hasIndex bool
}

func parseWhenPath(path string) ([]whenPathSegment, error) {
	parts := strings.Split(path, ".")
	segs := make([]whenPathSegment, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			return nil, fmt.Errorf("empty path segment")
		}
		seg := whenPathSegment{name: part}
		if i := strings.IndexByte(part, '['); i >= 0 {
			if !strings.HasSuffix(part, "]") || strings.Count(part, "[") != 1 || strings.Count(part, "]") != 1 {
				return nil, fmt.Errorf("invalid index in %q", part)
			}
			name := part[:i]
			idxStr := part[i+1 : len(part)-1]
			if name == "" || idxStr == "" {
				return nil, fmt.Errorf("invalid index in %q", part)
			}
			for _, c := range idxStr {
				if c < '0' || c > '9' {
					return nil, fmt.Errorf("invalid index in %q", part)
				}
			}
			idx, err := strconv.Atoi(idxStr)
			if err != nil || idx < 0 {
				return nil, fmt.Errorf("invalid index in %q", part)
			}
			seg = whenPathSegment{name: name, index: idx, hasIndex: true}
		} else if strings.ContainsAny(part, "[]") {
			return nil, fmt.Errorf("invalid index in %q", part)
		}
		segs = append(segs, seg)
	}
	return segs, nil
}

func whenSegmentPath(seg whenPathSegment) string {
	if seg.hasIndex {
		return fmt.Sprintf("%s[%d]", seg.name, seg.index)
	}
	return seg.name
}

func splitInputField(field string) (string, bool) {
	for _, prefix := range []string{"input.", "params."} {
		if strings.HasPrefix(field, prefix) {
			rest := strings.TrimPrefix(field, prefix)
			if rest != "" {
				return rest, true
			}
		}
	}
	return "", false
}
