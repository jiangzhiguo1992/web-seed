// external_protocol.go 校验 cap.protocols.external：出站外部协议（RPC / 三方 API）的定义与 operation 注册。
package check

import (
	"path/filepath"
)

// checkExternalProtocols 校验外部协议契约文件：字段结构、目标文件命名、operation ID 唯一并建立索引，
// 供 service step 的 kind=protocol 引用校验使用。
func (c *Checker) checkExternalProtocols(schema *Schema) {
	c.externalProtocolOps = map[string]bool{}
	if schema == nil {
		return
	}
	files := glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob))
	for _, file := range files {
		rel := relPath(c.root, file)
		doc, err := loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", rel, err)
			continue
		}
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkTargetFileName(schema, filepath.Base(rel), rel)
		c.checkStability(doc, rel)
		want := schema.Targets.FileID(filepath.Base(rel))
		fileID, _ := doc["id"].(string)
		if fileID != want {
			c.rulef("external-protocol", "%s: id %q must be %q", rel, fileID, want)
			continue
		}
		seenOps := map[string]bool{}
		ops := asList(doc["operations"])
		if len(ops) == 0 {
			c.rulef("external-protocol", "%s: operations must not be empty", rel)
		}
		for i, raw := range ops {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			if seenOps[id] {
				c.rulef("external-protocol", "%s: operations[%d] duplicate id %q", rel, i, id)
				continue
			}
			seenOps[id] = true
			fullID := fileID + ".operations." + id
			if c.externalProtocolOps[fullID] {
				c.rulef("external-protocol", "%s: duplicate external protocol operation %s", rel, fullID)
				continue
			}
			c.externalProtocolOps[fullID] = true
		}
	}
}
