package check

import (
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// splitPageStepOutput 拆 feature.pages.<page>.actions.<action>.steps.<step>.output.<name>[.<path>]。
func splitPageStepOutput(value string) (pageID, action, step, out, path string, ok bool) {
	const marker = ".output."
	idx := strings.Index(value, marker)
	if idx < 0 {
		return "", "", "", "", "", false
	}
	pageID, action, step, ok = contractid.SplitPageActionStepID(value[:idx])
	if !ok {
		return "", "", "", "", "", false
	}
	rest := value[idx+len(marker):]
	if rest == "" {
		return "", "", "", "", "", false
	}
	if dot := strings.IndexAny(rest, ".["); dot >= 0 {
		out, path = rest[:dot], rest[dot:]
		if dot < len(rest) && rest[dot] == '.' {
			path = rest[dot+1:]
		}
		return pageID, action, step, out, path, true
	}
	return pageID, action, step, rest, "", true
}

// splitPageInfoParam 解析 feature.pages.<page>.info.params.<signature>.<name>。
func splitPageInfoParam(value string) (pageID, signature, name string, ok bool) {
	parts := strings.Split(value, ".")
	if len(parts) != 7 || parts[0] != "feature" || parts[1] != "pages" || parts[3] != "info" || parts[4] != "params" {
		return "", "", "", false
	}
	return parts[0] + "." + parts[1] + "." + parts[2], parts[5], parts[6], true
}
