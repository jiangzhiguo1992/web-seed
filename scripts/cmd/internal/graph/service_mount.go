package graph

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/serviceplan"
)

func sortedMountKeys(m map[string]serviceplan.Mount) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// renderServiceMount 生成挂载摘要块。简单列表非空时用 block、空时用 [ ]，
// 事务链每条用 flow list，保持可读且便于精确定位漂移。
func renderServiceMount(mount serviceplan.Mount, protocols map[string]string) ([]string, error) {
	lines := []string{"mount:", "  name: " + mount.Name}
	appendList := func(name string, items []string) {
		if len(items) == 0 {
			lines = append(lines, "  "+name+": [ ]")
			return
		}
		lines = append(lines, "  "+name+":")
		for _, item := range items {
			lines = append(lines, "    - "+item)
		}
	}
	if len(mount.Handlers) == 0 {
		lines = append(lines, "  handlers: [ ]")
	} else {
		lines = append(lines, "  handlers:")
		for _, service := range mount.Handlers {
			protocol := protocols[service]
			if protocol == "" {
				return nil, fmt.Errorf("service %s has no http operation binding for mount.handlers", service)
			}
			lines = append(lines, fmt.Sprintf("    - { service: %s, protocol: %s }", service, yamlScalar(protocol)))
		}
	}
	appendList("publics", mount.Publics)
	appendList("internals", mount.Internals)
	if len(mount.Transactions) == 0 {
		lines = append(lines, "  transactions: [ ]")
	} else {
		lines = append(lines, "  transactions:")
		for _, chain := range mount.Transactions {
			lines = append(lines, "    - [ "+strings.Join(chain, ", ")+" ]")
		}
	}
	appendList("crons", mount.Crons)
	appendList("queues", mount.Queues)
	return lines, nil
}

// syncServiceMount 在 cap.services 文件的 do_not 之后、schemas 之前写回 mount。
func syncServiceMount(path string, mount serviceplan.Mount, protocols map[string]string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	original := string(raw)
	lines := strings.Split(strings.TrimSuffix(original, "\n"), "\n")

	// 先删除已有的顶层 mount 块，随后统一插在固定位置。
	for i := 0; i < len(lines); i++ {
		if lines[i] != "mount:" {
			continue
		}
		end := i + 1
		for end < len(lines) {
			line := lines[end]
			if line != "" && !strings.HasPrefix(line, " ") {
				break
			}
			end++
		}
		lines = append(lines[:i], lines[end:]...)
		break
	}

	insert := -1
	for i, line := range lines {
		if line != "do_not:" {
			continue
		}
		j := i + 1
		for j < len(lines) && (lines[j] == "" || strings.HasPrefix(lines[j], " ")) {
			j++
		}
		insert = j
		break
	}
	if insert < 0 {
		for i, line := range lines {
			if line == "schemas:" || line == "services:" {
				insert = i
				break
			}
		}
	}
	if insert < 0 {
		insert = len(lines)
	}
	rendered, err := renderServiceMount(mount, protocols)
	if err != nil {
		return false, err
	}
	block := append(rendered, "")
	lines = append(lines[:insert], append(block, lines[insert:]...)...)
	out := strings.Join(lines, "\n") + "\n"
	if out == original {
		return false, nil
	}
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func sameStringChains(a, b [][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}
