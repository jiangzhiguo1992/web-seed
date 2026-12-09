// backup.go 校验备份目标与 RPO/RTO。
package check

import (
	"path/filepath"
)

func (c *Checker) checkBackup() {
	path := filepath.Join(c.root, "contracts/platform/runtime/backup.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	engines := map[string]bool{}
	if sdoc, err := loadYAML(filepath.Join(c.root, "contracts/data/storage.yaml")); err == nil {
		for _, raw := range asList(sdoc["supported_engines"]) {
			if name, _ := raw.(string); name != "" {
				engines[name] = true
			}
		}
	}
	for i, raw := range asList(doc["targets"]) {
		target, _ := asMap(raw)
		engine, _ := target["engine"].(string)
		if engine != "" && len(engines) > 0 && !engines[engine] {
			c.rulef("backup-refs", "%s: targets[%d] engine %s is not in data.storage.supported_engines", rel, i, engine)
		}
		rpo, rpoOK := toInt(target["rpo_minutes"])
		rto, rtoOK := toInt(target["rto_minutes"])
		if rpoOK && rtoOK && rpo >= rto {
			c.rulef("backup-refs", "%s: targets[%d] rpo_minutes must be less than rto_minutes", rel, i)
		}
		if n, ok := toInt(target["retention_days"]); !ok || n < 1 {
			c.rulef("backup-refs", "%s: targets[%d] retention_days must be >= 1", rel, i)
		}
	}
}
