package check

import "strings"

func makeRecipe(content, target string) string {
	var b strings.Builder
	inBlock := false
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, target+":") {
			inBlock = true
			continue
		}
		if !inBlock {
			continue
		}
		if !strings.HasPrefix(line, "\t") {
			break
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}
