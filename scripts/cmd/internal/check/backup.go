// backup.go 校验备份目标与 platform.configs 中的 RPO/RTO。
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
		if engine == "" {
			continue
		}
		if len(engines) > 0 && !engines[engine] {
			c.rulef("backup-refs", "%s: targets[%d] engine %s is not in data.storage.supported_engines", rel, i, engine)
		}
		params := map[string]configParam{}
		for _, name := range []string{"schedule", "retention_days", "rpo_minutes", "rto_minutes"} {
			p, ok := c.configParamByPath("backend.operations.backup." + engine + "." + name)
			if !ok {
				c.rulef("backup-refs", "%s: targets[%d] requires backend.operations.backup.%s.%s in platform.configs", rel, i, engine, name)
				continue
			}
			params[name] = p
		}
		if rpo, ok := params["rpo_minutes"]; ok {
			if rto, ok := params["rto_minutes"]; ok {
				rpoN, rpoOK := toInt(rpo.Default)
				rtoN, rtoOK := toInt(rto.Default)
				if rpoOK && rtoOK && rpoN >= rtoN {
					c.rulef("backup-refs", "%s: targets[%d] rpo_minutes must be less than rto_minutes", rel, i)
				}
			}
		}
		if retention, ok := params["retention_days"]; ok {
			if n, ok := toInt(retention.Default); !ok || n < 1 {
				c.rulef("backup-refs", "%s: targets[%d] retention_days must be >= 1", rel, i)
			}
		}
	}
}
